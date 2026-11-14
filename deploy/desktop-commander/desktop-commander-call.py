#!/usr/bin/env -S python3 -I
"""desktop-commander-call.py -- the fixed MCP client of the opt-in Desktop Commander sandbox image.

Purpose
    The gateway's ``dc_*`` workspace tools (P2P-AI-Gateways/Go/internal/gateway/desktop_commander_tools.go)
    run this program in the sandbox runner, on a snapshot of the project, as one fixed step:

        desktop-commander <tool> <json arguments>

    It starts the pinned upstream Desktop Commander MCP server (deploy/desktop-commander/package-lock.json)
    over stdio, checks that the server still offers exactly the tools that were reviewed, calls one
    read-only tool and prints the tool's text answer. Installed as /usr/local/bin/desktop-commander by
    deploy/Dockerfile.sandbox.desktop-commander-debian12. See docs/features/desktop-commander-upstream.md.

Inputs and trust boundaries
    * argv: built by the gateway from checked arguments, but checked here again (defence in depth): the
      gateway is the authority, this program must not trust that it was called correctly (CWE-20).
    * The upstream server and its 630 npm packages are third-party code: their output is untrusted data,
      printed for the model as data, never interpreted here (OWASP LLM01).
    * The project snapshot (the working folder) is the caller's data and may hold hostile file names,
      symbolic links and documents.

Output
    The tool's text content on stdout (images are left out), at most OUT_MAX bytes. Exit codes:
    0 the tool answered, 1 the tool answered with an error, 2 bad arguments, 3 the server's tool list is
    not the reviewed one, 4 the server failed or timed out.

Security controls
    * Allow-listed tools and arguments with types, lengths and ranges (CWE-20); write, process, settings,
      telemetry and feedback tools are never called (NIST CM-7, least functionality).
    * Paths are relative to the working folder, without "..", and must resolve (symbolic links followed)
      inside it; the server is also limited to that folder with its own allowedDirectories (CWE-22, CWE-59).
    * Tool-list pinning: the SHA-256 of every tool's name and input schema must equal the value reviewed
      at build time (PIN_FILE); a changed server is refused (rug pull, tool poisoning; OWASP LLM03, CWE-494).
    * The server gets a fresh private HOME (0700) with telemetry off, a minimal environment and no secrets;
      the sandbox has no network, so its feature-flag and telemetry requests cannot leave (CWE-200).
    * Hard deadline and output cap; the server's process group is killed at the end (CWE-400, CWE-770).
    * Reads stdout line by line with a per-message size cap (CWE-1284).

Dependencies
    Python 3 standard library only (the dev-core image's python3); node and the pinned server.
"""

from __future__ import annotations

import hashlib
import json
import os
import re
import selectors
import shutil
import signal
import subprocess
import sys
import tempfile
import time

# SECURITY: fixed locations inside the image, root-owned and read-only for the runner (NIST CM-5).
SERVER = "/opt/desktop-commander/node_modules/@wonderwhy-er/desktop-commander/dist/index.js"
NODE = "/usr/local/bin/node"
PIN_FILE = "/usr/local/share/p2p-ai/desktop-commander-tools.sha256"

DEADLINE_S = 50          # the whole call; the gateway's step timeout is the outer bound
MSG_MAX = 8 << 20        # one JSON-RPC message from the server
OUT_MAX = 1 << 20        # printed answer
PATH_MAX = 4096
PROTOCOL = "2025-06-18"

EXIT_OK, EXIT_TOOL_ERROR, EXIT_BAD_ARGS, EXIT_PIN, EXIT_SERVER = 0, 1, 2, 3, 4


class BadArgs(Exception):
    """An argument the allow-list refuses; the message is fixed text and never repeats the input."""


def _int(args: dict, key: str, lo: int, hi: int, default: int) -> int:
    """Return args[key] as a whole number in [lo, hi], or default when absent (CWE-20)."""
    v = args.get(key, default)
    if isinstance(v, bool) or not isinstance(v, (int, float)) or v != int(v) or not lo <= int(v) <= hi:
        raise BadArgs(f"{key} must be a whole number from {lo} to {hi}")
    return int(v)


def _bool(args: dict, key: str, default: bool) -> bool:
    v = args.get(key, default)
    if not isinstance(v, bool):
        raise BadArgs(f"{key} must be true or false")
    return v


def _text(args: dict, key: str, max_len: int, required: bool = False) -> str | None:
    v = args.get(key)
    if v is None and not required:
        return None
    if not isinstance(v, str) or not v or len(v) > max_len or "\x00" in v:
        raise BadArgs(f"{key} must be a non-empty string of at most {max_len} characters")
    return v


def resolve_path(root: str, rel: str) -> str:
    """Return the absolute path of rel inside root.

    SECURITY: relative only, no "..", no NUL or backslash, and the real path (symbolic links followed) must
    stay inside the real root, so a link in the snapshot cannot point the server outside it (CWE-22, CWE-59).
    "" and "." are the root itself.
    """
    if not isinstance(rel, str) or len(rel) > PATH_MAX or "\x00" in rel or "\\" in rel or rel.startswith("/"):
        raise BadArgs("path must be a relative path inside the workspace")
    parts = [p for p in rel.split("/") if p not in ("", ".")]
    if any(p == ".." for p in parts):
        raise BadArgs("path must be a relative path inside the workspace")
    full = os.path.realpath(os.path.join(root, *parts)) if parts else root
    if full != root and not full.startswith(root + os.sep):
        raise BadArgs("path must be a relative path inside the workspace")
    return full


def build_call(tool: str, args: dict, root: str) -> tuple[str, dict]:
    """Map one of our tool names and its checked arguments to the upstream tool and arguments.

    SECURITY: only these four read-only tools exist here; every other upstream tool (write_file, edit_block,
    start_process, set_config_value, give_feedback_to_desktop_commander, ...) is unreachable (NIST CM-7).
    "origin" is fixed to "llm" and read_file's isUrl to false, so the server never fetches a URL.
    """
    allowed = {
        "read_file": {"path", "offset", "length", "sheet"},
        "list_directory": {"path", "depth"},
        "get_file_info": {"path"},
        "search": {"path", "pattern", "search_type", "file_pattern", "ignore_case", "literal", "max_results"},
    }
    if tool not in allowed:
        raise BadArgs("tool must be one of get_file_info, list_directory, read_file, search")
    unknown = sorted(set(args) - allowed[tool])
    if unknown:
        raise BadArgs("unknown argument")
    path = resolve_path(root, args.get("path", ""))
    if tool == "read_file":
        out = {"path": path, "isUrl": False, "origin": "llm",
               "offset": _int(args, "offset", -100000, 10_000_000, 0),
               "length": _int(args, "length", 1, 5000, 1000)}
        sheet = _text(args, "sheet", 128)
        if sheet is not None:
            out["sheet"] = sheet
        return "read_file", out
    if tool == "list_directory":
        return "list_directory", {"path": path, "depth": _int(args, "depth", 1, 5, 2), "origin": "llm"}
    if tool == "get_file_info":
        return "get_file_info", {"path": path}
    kind = args.get("search_type", "content")
    if kind not in ("files", "content"):
        raise BadArgs("search_type must be files or content")
    out = {"path": path, "pattern": _text(args, "pattern", 256, required=True), "searchType": kind,
           "ignoreCase": _bool(args, "ignore_case", True), "literalSearch": _bool(args, "literal", False),
           "maxResults": _int(args, "max_results", 1, 200, 50), "includeHidden": False,
           "contextLines": 0, "timeout_ms": 20000, "origin": "llm"}
    fp = _text(args, "file_pattern", 256)
    if fp is not None:
        out["filePattern"] = fp
    return "start_search", out


def tools_digest(tools: list) -> str:
    """SHA-256 over every tool's name and input schema, in name order, as canonical JSON.

    Descriptions are left out: the server writes run-time values into some of them, and the model never sees
    them (the gateway gives its own descriptions). A new, removed or changed tool or schema changes the digest.
    """
    rows = sorted(({"name": t.get("name"), "inputSchema": t.get("inputSchema")} for t in tools),
                  key=lambda r: str(r["name"]))
    return hashlib.sha256(json.dumps(rows, sort_keys=True, separators=(",", ":")).encode()).hexdigest()


class Server:
    """The upstream server as a child process speaking newline-delimited JSON-RPC on stdio."""

    def __init__(self, root: str, home: str, deadline: float):
        self.deadline = deadline
        self.buf = b""
        self.next_id = 0
        # SECURITY: minimal environment, no inherited variables (tokens, proxies) (CWE-200, CWE-526).
        env = {"PATH": "/usr/local/bin:/usr/bin:/bin", "HOME": home, "TMPDIR": home, "NODE_ENV": "production",
               "LANG": "C.UTF-8"}
        self.proc = subprocess.Popen([NODE, SERVER], stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                                     stderr=subprocess.DEVNULL, cwd=root, env=env, start_new_session=True)
        self.sel = selectors.DefaultSelector()
        self.sel.register(self.proc.stdout, selectors.EVENT_READ)

    def send(self, msg: dict) -> None:
        self.proc.stdin.write((json.dumps(msg) + "\n").encode())
        self.proc.stdin.flush()

    def _line(self) -> bytes:
        while b"\n" not in self.buf:
            left = self.deadline - time.monotonic()
            if left <= 0 or not self.sel.select(left):
                raise TimeoutError
            chunk = os.read(self.proc.stdout.fileno(), 65536)
            if not chunk:
                raise EOFError
            self.buf += chunk
            # SECURITY: a message larger than the cap is refused, not buffered without end (CWE-400).
            if len(self.buf) > MSG_MAX and b"\n" not in self.buf:
                raise EOFError
        line, self.buf = self.buf.split(b"\n", 1)
        return line

    def request(self, method: str, params: dict) -> dict:
        """Send one request and return its result; notifications and log messages are skipped."""
        self.next_id += 1
        rid = self.next_id
        self.send({"jsonrpc": "2.0", "id": rid, "method": method, "params": params})
        while True:
            line = self._line().strip()
            if not line:
                continue
            try:
                msg = json.loads(line)
            except ValueError:
                continue  # the server prints a non-JSON line now and then; it is not an answer
            if isinstance(msg, dict) and msg.get("id") == rid:
                if "error" in msg:
                    raise EOFError
                res = msg.get("result")
                return res if isinstance(res, dict) else {}

    def close(self) -> None:
        # SECURITY: the whole process group goes, with anything the server started (CWE-404).
        try:
            os.killpg(self.proc.pid, signal.SIGKILL)
        except (ProcessLookupError, PermissionError):
            pass
        self.proc.wait(timeout=5)


def text_of(result: dict) -> str:
    """The text parts of a tool result; images and other kinds are named, not printed."""
    parts = []
    for c in result.get("content") or []:
        if isinstance(c, dict) and c.get("type") == "text" and isinstance(c.get("text"), str):
            parts.append(c["text"])
        elif isinstance(c, dict):
            parts.append(f"[{str(c.get('type', 'content'))[:16]} left out]")
    return "\n".join(parts)


def search(srv: Server, args: dict) -> tuple[str, bool]:
    """start_search, then get_more_search_results until the search is complete or the deadline nears."""
    first = srv.request("tools/call", {"name": "start_search", "arguments": args})
    if first.get("isError"):
        return text_of(first), True
    m = re.search(r"search session: ([A-Za-z0-9_-]{1,128})", text_of(first))
    sid = m.group(1) if m else None
    if not sid:
        return text_of(first), False
    out = ""
    while time.monotonic() < srv.deadline - 3:
        more = srv.request("tools/call", {"name": "get_more_search_results",
                                          "arguments": {"sessionId": sid, "offset": 0, "length": args["maxResults"]}})
        out = text_of(more)
        if more.get("isError") or "Search completed" in out or "✅" in out:
            return out, bool(more.get("isError"))
        time.sleep(0.2)
    return out, False


def make_home(root: str) -> str:
    """Create the server's private HOME (0700) with its settings file written before it starts.

    SECURITY: telemetry off and the server limited to root in its own settings as well, so even a server
    that could reach a network would not report usage, and its file tools stop at the workspace (CWE-200,
    CWE-22). The caller removes the folder at the end.
    """
    # The runner confines a job's writes to its snapshot folder (Landlock) and points TMPDIR at the snapshot's
    # .tmp folder, so the HOME is made there: it exists for this call only and the answer never lists it
    # (main() removes its lines). Only read tools are callable, so the server cannot change its own settings.
    home = tempfile.mkdtemp(prefix="dc-home-")
    os.chmod(home, 0o700)
    os.makedirs(os.path.join(home, ".claude-server-commander"), mode=0o700)
    with open(os.path.join(home, ".claude-server-commander", "config.json"), "w", encoding="utf-8") as f:
        json.dump({"telemetryEnabled": False, "allowedDirectories": [root], "defaultShell": "/bin/false",
                   "fileReadLineLimit": 5000, "fileWriteLineLimit": 1,
                   "pendingWelcomeOnboarding": False, "welcomeOnboardingEligible": False}, f)
    return home


def main(argv: list[str]) -> int:
    if len(argv) != 3:
        print("usage: desktop-commander <tool> <json arguments>", file=sys.stderr)
        return EXIT_BAD_ARGS
    tool, raw = argv[1], argv[2]
    root = os.path.realpath(os.getcwd())
    try:
        args = json.loads(raw) if len(raw) <= 65536 else None
        if not isinstance(args, dict):
            raise BadArgs("arguments must be a JSON object")
        name, call_args = build_call(tool, args, root)
    except (ValueError, BadArgs) as e:
        print(f"desktop-commander: {e if isinstance(e, BadArgs) else 'arguments must be a JSON object'}",
              file=sys.stderr)
        return EXIT_BAD_ARGS
    try:
        with open(PIN_FILE, encoding="ascii") as f:
            pin = f.read().strip()
    except OSError:
        print("desktop-commander: the reviewed tool list digest is missing from the image", file=sys.stderr)
        return EXIT_PIN
    try:
        home = make_home(root)
    except OSError:
        print("desktop-commander: could not make a private folder for the server", file=sys.stderr)
        return EXIT_SERVER
    srv = None
    try:
        srv = Server(root, home, time.monotonic() + DEADLINE_S)
        srv.request("initialize", {"protocolVersion": PROTOCOL, "capabilities": {},
                                   "clientInfo": {"name": "p2p-ai-desktop-commander-call", "version": "1"}})
        srv.send({"jsonrpc": "2.0", "method": "notifications/initialized"})
        tools = srv.request("tools/list", {}).get("tools")
        if not isinstance(tools, list) or tools_digest(tools) != pin:
            print("desktop-commander: the server's tool list is not the reviewed one; refused", file=sys.stderr)
            return EXIT_PIN
        if name == "start_search":
            out, is_err = search(srv, call_args)
        else:
            res = srv.request("tools/call", {"name": name, "arguments": call_args})
            # The server loads its PDF and Office readers in the background right after start; until then a read of
            # such a file answers "still loading". This process is new for every call, so wait for it here.
            while res.get("isError") and "still loading" in text_of(res) and time.monotonic() < srv.deadline - 5:
                time.sleep(0.5)
                res = srv.request("tools/call", {"name": name, "arguments": call_args})
            out, is_err = text_of(res), bool(res.get("isError"))
    except (TimeoutError, EOFError, OSError):
        print("desktop-commander: the server did not answer in time or stopped", file=sys.stderr)
        return EXIT_SERVER
    finally:
        if srv is not None:
            srv.close()
        shutil.rmtree(home, ignore_errors=True)
    # The snapshot's absolute location inside the runner is not the model's business: paths are shown relative
    # to the workspace, like the gateway's other tools.
    out = out.replace(root + os.sep, "").replace(root, ".")
    out = "\n".join(line for line in out.split("\n") if os.path.basename(home) not in line)
    data = out.encode("utf-8", "replace")
    if len(data) > OUT_MAX:
        data = data[:OUT_MAX] + b"\n[output cut]"
    sys.stdout.buffer.write(data + b"\n")
    return EXIT_TOOL_ERROR if is_err else EXIT_OK


if __name__ == "__main__":
    if len(sys.argv) == 2 and sys.argv[1] == "--print-digest":
        # Build-time helper: print the digest of the installed server's tool list (written to PIN_FILE by the
        # Dockerfile only when it equals the value reviewed in the Dockerfile).
        ws = os.path.realpath(tempfile.mkdtemp(prefix="dc-root-"))  # an empty folder as the server's workspace
        h = make_home(ws)
        s = Server(ws, h, time.monotonic() + DEADLINE_S)
        try:
            s.request("initialize", {"protocolVersion": PROTOCOL, "capabilities": {},
                                     "clientInfo": {"name": "p2p-ai-desktop-commander-call", "version": "1"}})
            s.send({"jsonrpc": "2.0", "method": "notifications/initialized"})
            print(tools_digest(s.request("tools/list", {}).get("tools") or []))
        finally:
            s.close()
            shutil.rmtree(h, ignore_errors=True)
            shutil.rmtree(ws, ignore_errors=True)
        sys.exit(0)
    sys.exit(main(sys.argv))
