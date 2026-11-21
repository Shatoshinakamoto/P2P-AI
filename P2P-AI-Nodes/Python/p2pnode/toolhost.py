"""Workspace tools on the Python node: the fs-workspace MCP toolkit under Node.js (tools_v1; port of the Go node's
``toolhost.go`` and ``workspace_tool.go``, 2026-11-17).

Purpose: with ``mcp_host.enabled`` and a ``workspace_root``, the node starts the pinned fs-workspace toolkit
(``toolkit.py``) as a Node.js 22.13+ child, talks MCP to it over stdin/stdout (newline-delimited JSON-RPC 2.0:
initialize, tools/list, tools/call, ping, notifications/cancelled) and answers the gateway's signed
``workspace_tool`` commands with it, as the Go node does (docs/features/node-workspace-tools.md). The supervisor pings
the child, restarts it with backoff and gives up after a crash loop. TandemForge turns this on only when its owner
opted in to project copies and a Node.js 22.13+ binary is found (ADR-0006).

Command (signed like every command; NODE-SPEC 3.2 extension shared with the Go node):
    workspace_tool {workspace_id, tool, arguments: {...}, timeout_ms?, origin}
Result fields (flat, next to command_id and ok): {workspace_id, tool, is_error, untrusted: true, structured | text}.
A tool that ran but failed is ok:true with is_error:true, as in MCP; ok:false means the call did not run.

Inputs / trust boundaries: the command is Ed25519-signed by the trusted gateway and passed the WORKSPACE policy in
``node.py``, but the tool arguments were written by a model, so they are checked here before the call reaches the
toolkit, and the toolkit checks them again. Everything the child writes (results, errors, stderr) is untrusted.

Security controls:
  - Off by default (NIST CM-7). ``node_path`` must be an absolute path to a regular, executable file: no PATH lookup
    (CWE-426, CWE-427). Node.js 22.13 or later is required (stable permission model).
  - The child runs under Node's permission model: reads only the toolkit folder and the workspace root, writes only
    the workspace root, no child processes, workers, add-ons or WASI; code generation from strings is off,
    ``__proto__`` throws, the heap is capped (NIST AC-6, CWE-94, CWE-1321, CWE-400). A root or temp path holding ``,``
    or ``*`` is refused, since the permission flags would read them as a list or a wildcard.
  - Linux: an empty network namespace (``network_isolation`` auto/required) so the toolkit cannot reach the network
    (NIST SC-7), and the child dies with the node (PR_SET_PDEATHSIG). Windows: no console window.
  - A fixed, minimal environment: nothing inherited (no NODE_OPTIONS, proxies or tokens) (CWE-526, CWE-15).
  - Integrity: checked toolkit files (``toolkit.py``); the server name, version, MCP version and the SHA-256 of the
    tool manifest must match the pins, or the tools stay off (NIST SI-7).
  - Deny by default: only tools in the pinned table; write tools refused read-only; snapshot tools only on project
    copies; every path argument canonical and portable; arguments at most 4 MiB; a deadline of 1 s to
    ``call_timeout_s``; at most ``max_concurrent`` calls; one operation per workspace at a time (CWE-22, CWE-41,
    CWE-400, CWE-362, NIST AC-3).
  - Bounded protocol: a message over ``max_output_bytes`` + 4 KiB restarts the child; only text content and object
    structuredContent are accepted, at most 16 content items; requests from the child (sampling, roots, elicitation)
    are refused (CWE-400, CWE-20).
  - Results carry ``untrusted: true``: data for the model, never instructions (OWASP LLM01).
  - Logs carry tool names, workspace ids, outcomes and durations only; the child's stderr is stripped of control
    characters, cut to 200 bytes and limited to 20 lines a minute (CWE-117, CWE-532, CWE-400). Errors are fixed codes
    and texts (CWE-209).

Dependencies: Python standard library only (``subprocess``, ``threading``, ``json``, ``ctypes`` on Linux).
"""
import json
import logging
import os
import re
import stat
import subprocess
import sys
import tempfile
import threading
import time

from . import file_history, toolkit, workspace
from .config import VERSION

log = logging.getLogger("p2pnode.toolhost")

# Advertised in capabilities.workspace.features while the toolkit runs.
FEATURE = "tools_v1"
MCP_PROTOCOL_VERSION = "2025-06-18"
MCP_PROTOCOL_VERSIONS = frozenset({"2025-06-18", "2025-03-26"})
META_WORKSPACE = "p2p-ai/workspace_id"
MIN_NODE = (22, 13)
_NODE_VERSION_RE = re.compile(r"v(\d+)\.(\d+)\.(\d+)\s*")
# Timing and size limits, the Go node's values (toolhost.go).
HANDSHAKE_TIMEOUT_S = 15.0
PING_EVERY_S = 30.0
PING_TIMEOUT_S = 5.0
RESTART_BACKOFF_S = 1.0
MAX_BACKOFF_S = 60.0
MAX_RESTARTS = 5
RESTART_WINDOW_S = 600.0
MAX_TIMEOUTS_IN_ROW = 3
MAX_CONTENT_ITEMS = 16
HEAP_LIMIT_MB = 256
MAX_TOOL_ARG_BYTES = 4 << 20
MIN_TOOL_TIMEOUT_S = 1.0
# The Go node's general workspace id pattern (workspace.go); '.'-prefixed names are the node's own folders.
WORKSPACE_ID_RE = re.compile(r"[A-Za-z0-9][A-Za-z0-9._-]{0,79}")

DEFAULTS = {"enabled": False, "node_path": "", "read_only": False, "call_timeout_s": 30, "max_concurrent": 4,
            "max_output_bytes": 1 << 20, "network_isolation": "auto"}

NET_ISOLATION_SUPPORTED = sys.platform.startswith("linux") and hasattr(os, "unshare")


class ToolHostError(Exception):
    """The tool host could not start (fixed message, no paths or OS errors; CWE-209)."""


def validate(raw):
    """Check the ``mcp_host`` config block; return it with defaults filled in.

    Raises ValueError with a fixed message for an unknown type or an out-of-range value (never clamped, CWE-1287).
    """
    if raw is None:
        raw = {}
    if not isinstance(raw, dict):
        raise ValueError("mcp_host must be an object")
    m = dict(DEFAULTS)
    m.update({k: v for k, v in raw.items() if k in DEFAULTS})

    def whole(key, lo, hi):
        v = m[key]
        if isinstance(v, float) and v.is_integer():
            v = int(v)
        if isinstance(v, bool) or not isinstance(v, int) or not lo <= v <= hi:
            raise ValueError("mcp_host.%s must be a whole number from %d to %d" % (key, lo, hi))
        m[key] = v

    for key in ("enabled", "read_only"):
        if not isinstance(m[key], bool):
            raise ValueError("mcp_host.%s must be true or false" % key)
    whole("call_timeout_s", 1, 300)
    whole("max_concurrent", 1, 16)
    whole("max_output_bytes", 64 << 10, 8 << 20)
    if m["network_isolation"] not in ("auto", "required", "off"):
        raise ValueError('mcp_host.network_isolation must be "auto", "required" or "off"')
    p = m["node_path"]
    if not isinstance(p, str) or "\x00" in p or len(p) > 4096:
        raise ValueError("mcp_host.node_path must be a string")
    if m["enabled"] and (not p or not os.path.isabs(p)):
        # SECURITY: an absolute path only, never a PATH lookup (CWE-426).
        raise ValueError("mcp_host.node_path must be an absolute path")
    return m


# ---- the Node.js binary ----
def check_node_binary(p):
    """Resolve ``p`` to a regular, executable file; raise ToolHostError otherwise.

    Security: absolute path only, links resolved, so a planted ``node`` on the PATH is never started (CWE-426/427).
    """
    if not isinstance(p, str) or not p or not os.path.isabs(p):
        raise ToolHostError("mcp_host.node_path must be an absolute path")
    real = os.path.realpath(p)
    try:
        st = os.stat(real)
    except OSError:
        raise ToolHostError("mcp_host.node_path does not exist") from None
    if not stat.S_ISREG(st.st_mode):
        raise ToolHostError("mcp_host.node_path is not a regular file")
    if os.name != "nt" and not st.st_mode & 0o111:
        raise ToolHostError("mcp_host.node_path is not executable")
    return real


def tool_env():
    """The child's whole environment.

    Security: nothing is inherited (CWE-526): no NODE_OPTIONS (which could load code), no proxy settings, no tokens.
    Windows needs SystemRoot for the C runtime.
    """
    env = {"LANG": "C.UTF-8", "TZ": "UTC"}
    if os.name == "nt" and os.environ.get("SystemRoot"):
        env["SystemRoot"] = os.environ["SystemRoot"]
    return env


def _creationflags():
    # SECURITY/UX: no console window for the child on Windows (it is a background helper).
    return getattr(subprocess, "CREATE_NO_WINDOW", 0) if os.name == "nt" else 0


def node_version(binary):
    """Run ``node --version`` (minimal environment, 10 s, 64 bytes read) and require 22.13 or later.

    Returns the version as ``vX.Y.Z``. Raises ToolHostError.
    """
    try:
        p = subprocess.Popen([binary, "--version"], stdin=subprocess.DEVNULL, stdout=subprocess.PIPE,
                             stderr=subprocess.DEVNULL, env=tool_env(), close_fds=True,
                             creationflags=_creationflags())
    except OSError:
        raise ToolHostError("mcp_host.node_path did not run") from None
    timer = threading.Timer(10.0, p.kill)
    timer.start()
    try:
        out = p.stdout.read(64)  # SECURITY: bounded read of a program's output (CWE-400)
        p.kill()
        p.wait()
    finally:
        timer.cancel()
        p.stdout.close()
    return parse_node_version(out.decode("ascii", "replace"))


def parse_node_version(text):
    """``vX.Y.Z`` from ``node --version`` output when it is at least MIN_NODE; raise ToolHostError otherwise."""
    m = _NODE_VERSION_RE.fullmatch(text)
    if m is None:
        raise ToolHostError("mcp_host.node_path did not report a Node.js version")
    major, minor = int(m.group(1)), int(m.group(2))
    if (major, minor) < MIN_NODE:
        raise ToolHostError("mcp_host needs Node.js %d.%d or later (found %s)" % (MIN_NODE + (text.strip()[:20],)))
    return "v%s.%s.%s" % m.groups()


def find_node():
    """An absolute path to a Node.js 22.13+ binary found on this computer's PATH, or None.

    For an embedding app (TandemForge) that turns the tools on only when Node.js is present: it resolves the binary
    once, at opt-in, and then passes the absolute path as ``mcp_host.node_path``, so the node itself never searches
    the PATH. Security: the result is checked like any configured ``node_path`` (regular, executable, version).
    """
    import shutil
    for name in ("node", "node.exe") if os.name == "nt" else ("node",):
        p = shutil.which(name)
        if not p:
            continue
        try:
            real = check_node_binary(os.path.abspath(p))
            node_version(real)
            return real
        except ToolHostError:
            continue
    return None


# ---- one child process ----
class _HostDown(Exception):
    """The child is gone; ``err`` is the WorkspaceError a caller reports."""


class _Deadline(Exception):
    pass


class _RpcError(Exception):
    def __init__(self, code):
        super().__init__("json-rpc error %d" % code)
        self.code = code


ERR_HOST_DOWN = ("unavailable", "workspace tools are not running on this node")


def _preexec(isolate):
    """The child's set-up between fork and exec (Linux): die with the node; optionally an empty network namespace.

    Only system calls run here (no locks, no imports), as needed after a fork in a threaded program.
    """
    libc = _libc()
    uid, gid = os.getuid(), os.getgid()

    def run():
        if libc is not None:
            libc.prctl(1, 9, 0, 0, 0)  # PR_SET_PDEATHSIG, SIGKILL: no orphaned toolkit (CWE-404)
        if isolate:
            # SECURITY: a new user namespace mapping only our own ids, and a network namespace with only a down
            # loopback, so the toolkit cannot open any connection (NIST SC-7). Unprivileged; fails in containers
            # that forbid namespaces, where "auto" retries without.
            os.unshare(os.CLONE_NEWUSER | os.CLONE_NEWNET)
            for name, data in (("setgroups", b"deny"), ("uid_map", b"%d %d 1" % (uid, uid)),
                               ("gid_map", b"%d %d 1" % (gid, gid))):
                fd = os.open("/proc/self/" + name, os.O_WRONLY)
                try:
                    os.write(fd, data)
                finally:
                    os.close(fd)
    return run


_LIBC = []


def _libc():
    if not sys.platform.startswith("linux"):
        return None
    if not _LIBC:
        try:
            import ctypes
            _LIBC.append(ctypes.CDLL(None, use_errno=True))
        except (OSError, ImportError):
            _LIBC.append(None)
    return _LIBC[0]


class _Proc:
    """One running toolkit child: its pipes, reader threads and pending requests."""

    def __init__(self, popen, max_line):
        self.popen = popen
        self.max_line = max_line
        self.started = time.monotonic()
        self.done = threading.Event()
        self._wmu = threading.Lock()
        self._pmu = threading.Lock()
        self._pending = {}  # id -> [Event, message or None]
        self._next = 0
        self._closed = False
        self._exit_err = ERR_HOST_DOWN
        self._err_done = threading.Event()
        threading.Thread(target=self._drain_stderr, name="toolkit-stderr", daemon=True).start()
        threading.Thread(target=self._read_loop, name="toolkit-reader", daemon=True).start()

    def kill(self):
        try:
            self.popen.kill()
        except OSError:
            pass

    def _set_exit_err(self, err):
        with self._pmu:
            if self._exit_err == ERR_HOST_DOWN:
                self._exit_err = err

    def _read_loop(self):
        out = self.popen.stdout
        try:
            while True:
                line = out.readline(self.max_line + 2)
                if not line:
                    break
                if len(line) > self.max_line + 1:
                    # SECURITY: an oversized message is a protocol violation (CWE-400).
                    log.warning("workspace tools: the toolkit sent a message over %d bytes; restarting it",
                                self.max_line)
                    self._set_exit_err(("resource_exhausted", "the tool result is larger than this node returns"))
                    break
                if line.strip():
                    self._dispatch(line)
        except (OSError, ValueError):
            pass
        self.kill()
        try:
            while out.read(65536):  # drain before wait
                pass
        except (OSError, ValueError):
            pass
        self._err_done.wait(5.0)
        try:
            self.popen.wait(10.0)
        except subprocess.TimeoutExpired:
            pass
        for f in (self.popen.stdout, self.popen.stderr, self.popen.stdin):
            try:
                f.close()
            except (OSError, ValueError):
                pass
        with self._pmu:
            self._closed = True
            # done is set before the waiting calls fail, so a caller that sees its call fail also sees the host down.
            self.done.set()
            for slot in self._pending.values():
                slot[0].set()
            self._pending.clear()

    def _dispatch(self, line):
        try:
            m = json.loads(line)
        except ValueError:
            return  # not JSON: ignored (never logged, it may hold data)
        if not isinstance(m, dict) or m.get("jsonrpc") != "2.0":
            return
        if isinstance(m.get("method"), str):
            rid = m.get("id")
            if rid is not None:
                # SECURITY: the toolkit may not ask the node for anything (sampling, roots, elicitation): denied.
                reply = {"jsonrpc": "2.0", "id": rid, "error": {"code": -32601, "message": "not supported"}}
                threading.Thread(target=self._write_quiet, args=(reply, 5.0), daemon=True).start()
            return  # notifications (progress, logging) are not used
        rid = m.get("id")
        if isinstance(rid, bool) or not isinstance(rid, int):
            return
        with self._pmu:
            slot = self._pending.pop(rid, None)
        if slot is not None:
            slot[1] = m
            slot[0].set()

    def _drain_stderr(self):
        """Log the child's stderr: control characters removed, lines cut to 200 bytes, at most 20 lines a minute.

        Security: log injection and flooding (CWE-117, CWE-400); the toolkit writes fixed messages only there.
        """
        err = self.popen.stderr
        window, n, dropped = time.monotonic(), 0, 0
        try:
            while True:
                line = err.readline(4097)
                if not line:
                    break
                if len(line) > 4096 and not line.endswith(b"\n"):
                    line = b"(line too long)"
                    while True:  # skip the rest of that line
                        rest = err.readline(4097)
                        if not rest or rest.endswith(b"\n"):
                            break
                if time.monotonic() - window > 60:
                    if dropped:
                        log.warning("workspace tools: %d toolkit log line(s) dropped", dropped)
                    window, n, dropped = time.monotonic(), 0, 0
                if n >= 20:
                    dropped += 1
                    continue
                n += 1
                text = line.decode("utf-8", "replace")
                clean = "".join(c for c in text if ord(c) >= 0x20 and ord(c) != 0x7F)[:200]
                log.info("workspace tools: toolkit: %s", clean)
        except (OSError, ValueError):
            pass
        finally:
            self._err_done.set()

    def write(self, msg, timeout):
        """Send one message. A write that does not finish in ``timeout`` seconds kills the child (which ends the
        write), so a child that stops reading cannot hang the node. Raises _Deadline or _HostDown."""
        data = (json.dumps(msg, separators=(",", ":"), ensure_ascii=False) + "\n").encode("utf-8")
        fired = []

        def expire():
            fired.append(True)
            self.kill()

        with self._wmu:
            timer = threading.Timer(max(timeout, 0.001), expire)
            timer.daemon = True
            timer.start()
            try:
                self.popen.stdin.write(data)
                self.popen.stdin.flush()
            except (OSError, ValueError):
                if fired:
                    raise _Deadline() from None
                raise _HostDown() from None
            finally:
                timer.cancel()

    def _write_quiet(self, msg, timeout):
        try:
            self.write(msg, timeout)
        except (_Deadline, _HostDown):
            pass

    def notify(self, method, params, timeout):
        self.write({"jsonrpc": "2.0", "method": method, "params": params}, timeout)

    def exit_err(self):
        with self._pmu:
            return self._exit_err

    def request(self, method, params, timeout, stop=None):
        """Send a request and wait for its answer (a dict ``result``).

        When ``timeout`` passes or ``stop`` is set first, the toolkit gets notifications/cancelled and _Deadline is
        raised. Raises _HostDown when the child is gone, _RpcError for a JSON-RPC error answer (its message is
        toolkit output and is not kept).
        """
        deadline = time.monotonic() + timeout
        slot = [threading.Event(), None]
        with self._pmu:
            if self._closed:
                raise _HostDown()
            self._next += 1
            rid = self._next
            self._pending[rid] = slot
        try:
            self.write({"jsonrpc": "2.0", "id": rid, "method": method, "params": params},
                       deadline - time.monotonic())
        except (_Deadline, _HostDown):
            self._forget(rid)
            raise
        while True:
            left = deadline - time.monotonic()
            if slot[0].wait(min(max(left, 0), 0.25)):
                break
            if left <= 0 or (stop is not None and stop.is_set()):
                self._forget(rid)
                self._write_quiet({"jsonrpc": "2.0", "method": "notifications/cancelled",
                                   "params": {"requestId": rid, "reason": "deadline"}}, 2.0)
                raise _Deadline()
        m = slot[1]
        if m is None:
            raise _HostDown()
        err = m.get("error")
        if err is not None:
            code = err.get("code") if isinstance(err, dict) else None
            raise _RpcError(code if isinstance(code, int) and not isinstance(code, bool) else -32603)
        res = m.get("result")
        if not isinstance(res, dict):
            raise _RpcError(-32603)
        return res

    def _forget(self, rid):
        with self._pmu:
            self._pending.pop(rid, None)


def parse_tool_result(raw):
    """Check a CallToolResult: text content only, at most 16 items, structuredContent an object.

    Returns ``(is_error, structured or None, text)``. Raises WorkspaceError ``internal`` for anything else.
    Security: images, audio and embedded resources are not part of this toolkit and are refused (CWE-20).
    """
    bad = workspace.WorkspaceError("internal", "the toolkit sent an invalid result")
    content = raw.get("content", [])
    is_error = raw.get("isError", False)
    if content is None:
        content = []
    if not isinstance(content, list) or len(content) > MAX_CONTENT_ITEMS or not isinstance(is_error, bool):
        raise bad
    sc = raw.get("structuredContent")
    if sc is not None:
        if not isinstance(sc, dict):
            raise bad
        return is_error, sc, ""
    parts = []
    for c in content:
        if not isinstance(c, dict) or c.get("type") != "text":
            raise bad
        t = c.get("text", "")
        if not isinstance(t, str):
            raise bad
        parts.append(t)
    return is_error, None, "".join(parts)


# ---- the host ----
class ToolHost:
    """The supervised toolkit child for one workspace root.

    Args:
        cfg (dict): the checked ``mcp_host`` block (``validate``).
        root (str): the node's workspace_root (``workspace.Manager.root``).
        limits (dict): ``max_file_bytes``, ``max_workspace_bytes``, ``max_entries`` passed to the toolkit.
        source, pins: test seams for the toolkit files (``toolkit.read_files``).
    Raises:
        ToolHostError: the configuration, the Node.js binary, the toolkit files or the handshake failed. The node then
        refuses to start, so a misconfiguration is visible instead of silently disabling tools (as the Go node).
    """

    ping_every = PING_EVERY_S
    restart_backoff = RESTART_BACKOFF_S

    def __init__(self, cfg, root, limits, source=toolkit.SOURCE_DIR, pins=None):
        self.cfg = cfg
        if cfg["network_isolation"] == "required" and not NET_ISOLATION_SUPPORTED:
            raise ToolHostError('mcp_host.network_isolation "required" is only supported on Linux')
        self.node_bin = check_node_binary(cfg["node_path"])
        self.node_ver = node_version(self.node_bin)
        self.root = os.path.realpath(root)
        base = os.path.realpath(tempfile.gettempdir())
        # SECURITY: Node.js permission flags treat ',' as a list separator in some versions and '*' as a wildcard; a
        # path holding either would grant more than intended (CWE-41, NIST AC-6).
        if any(c in self.root or c in base for c in ",*"):
            raise ToolHostError("workspace_root and the temporary folder must not contain ',' or '*'")
        self.limits = limits
        try:
            files = toolkit.read_files(source, pins)
            self.kit_dir = toolkit.extract(files, base)
        except toolkit.ToolkitError as e:
            raise ToolHostError("workspace tools: %s" % e) from None
        self._mu = threading.Lock()
        self._sem = threading.BoundedSemaphore(cfg["max_concurrent"])
        self._stop = threading.Event()
        self._restarts = []
        self._timeouts = 0
        self._closed = False
        try:
            self.proc, self.isolated = self._spawn()
        except ToolHostError:
            toolkit.remove_dir(self.kit_dir)
            raise
        self.state = "ready"
        log.info("workspace tools: %s %s ready (Node.js %s, %d tools, read-only %s, network isolated %s)",
                 toolkit.NAME, toolkit.VERSION, self.node_ver, len(toolkit.TOOLS), cfg["read_only"], self.isolated)
        self._sup = threading.Thread(target=self._supervise, name="toolkit-supervisor", daemon=True)
        self._sup.start()

    def node_args(self):
        """The child's command line (see the toolkit's server.mjs)."""
        a = ["--permission", "--allow-fs-read=" + self.kit_dir, "--allow-fs-read=" + self.root,
             "--allow-fs-write=" + self.root, "--disallow-code-generation-from-strings", "--disable-proto=throw",
             "--max-old-space-size=%d" % HEAP_LIMIT_MB, os.path.join(self.kit_dir, toolkit.ENTRY),
             "--root", self.root, "--max-file-bytes", str(int(self.limits["max_file_bytes"])),
             "--max-workspace-bytes", str(int(self.limits["max_workspace_bytes"])),
             "--max-entries", str(int(self.limits["max_entries"])),
             "--max-output-bytes", str(int(self.cfg["max_output_bytes"]))]
        if self.cfg["read_only"]:
            a.append("--read-only")
        return a

    def _start(self, isolate):
        try:
            popen = subprocess.Popen(
                [self.node_bin] + self.node_args(), stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                stderr=subprocess.PIPE, env=tool_env(), cwd=self.kit_dir, close_fds=True,
                creationflags=_creationflags(),
                preexec_fn=_preexec(isolate) if sys.platform.startswith("linux") else None)
        except (OSError, subprocess.SubprocessError):
            raise ToolHostError("workspace tools: cannot start the toolkit") from None
        return _Proc(popen, int(self.cfg["max_output_bytes"]) + 4096)

    def _spawn(self):
        """Start a child and complete the handshake; return ``(proc, network isolated)``."""
        isolate = NET_ISOLATION_SUPPORTED and self.cfg["network_isolation"] != "off"
        try:
            p = self._start(isolate)
        except ToolHostError:
            if not (isolate and self.cfg["network_isolation"] == "auto"):
                raise
            # Containers usually forbid new namespaces: the process cannot even be created. "auto" runs without.
            log.warning("workspace tools: network isolation unavailable here; running the toolkit without it "
                        "(network_isolation auto)")
            isolate = False
            p = self._start(False)
        try:
            self._handshake(p)
        except ToolHostError:
            p.kill()
            p.done.wait(10.0)
            raise
        return p, isolate

    def _handshake(self, p):
        """initialize, notifications/initialized and tools/list, each answer checked against the pins."""
        deadline = time.monotonic() + HANDSHAKE_TIMEOUT_S

        def left():
            return max(deadline - time.monotonic(), 0.001)

        try:
            init = p.request("initialize", {"protocolVersion": MCP_PROTOCOL_VERSION, "capabilities": {},
                                            "clientInfo": {"name": "p2p-ai-node", "version": VERSION}}, left())
        except (_Deadline, _HostDown, _RpcError):
            raise ToolHostError("workspace tools: the toolkit did not complete initialize") from None
        info = init.get("serverInfo") if isinstance(init.get("serverInfo"), dict) else {}
        if init.get("protocolVersion") not in MCP_PROTOCOL_VERSIONS:
            raise ToolHostError("workspace tools: the toolkit speaks an unsupported MCP version")
        if info.get("name") != toolkit.SERVER_NAME or info.get("version") != toolkit.VERSION:
            raise ToolHostError("workspace tools: the toolkit is not the expected server or version")
        try:
            p.notify("notifications/initialized", {}, left())
        except (_Deadline, _HostDown):
            raise ToolHostError("workspace tools: the toolkit stopped during initialize") from None
        try:
            lst = p.request("tools/list", {}, left())
        except (_Deadline, _HostDown, _RpcError):
            raise ToolHostError("workspace tools: the toolkit did not list its tools") from None
        if lst.get("nextCursor") not in (None, ""):
            raise ToolHostError("workspace tools: the toolkit sent an invalid tool list")
        try:
            digest, names = toolkit.manifest_digest(lst.get("tools"))
        except ValueError:
            raise ToolHostError("workspace tools: the toolkit sent an invalid tool list") from None
        # SECURITY: fixed, pinned manifest; anything else keeps the tools off (NIST SI-7).
        if digest != toolkit.MANIFEST_SHA256 or names != toolkit.tool_names():
            raise ToolHostError("workspace tools: the toolkit's tool manifest does not match its pinned digest")

    # ---- supervision ----
    def _supervise(self):
        """Restart the child when it exits (backoff, crash-loop limit) and ping it while it runs."""
        backoff = self.restart_backoff
        while not self._stop.is_set():
            with self._mu:
                p = self.proc
            if p is None:
                if self._stop.wait(backoff):
                    return
                if not self._allow_restart():
                    self._set_state("failed")
                    log.error("workspace tools: the toolkit failed %d times in %d minutes; workspace tools stay off "
                              "until the node restarts", MAX_RESTARTS, RESTART_WINDOW_S // 60)
                    return
                try:
                    np, iso = self._spawn()
                except ToolHostError as e:
                    log.warning("workspace tools: restart failed: %s", e)
                    backoff = min(backoff * 2, MAX_BACKOFF_S)
                    continue
                with self._mu:
                    if self.state == "stopped":
                        np.kill()
                        return
                    self.proc, self.state, self._timeouts, self.isolated = np, "ready", 0, iso
                log.info("workspace tools: toolkit restarted")
                continue
            exited = p.done.wait(self.ping_every)
            if self._stop.is_set():
                return
            if exited:
                with self._mu:
                    if self.proc is p:
                        self.proc, self.state = None, "restarting"
                if time.monotonic() - p.started > 60:
                    backoff = self.restart_backoff
                else:
                    backoff = min(backoff * 2, MAX_BACKOFF_S)
                log.warning("workspace tools: the toolkit stopped; restarting in %.1f s", backoff)
                continue
            # SECURITY: a child that stops answering is replaced, so a wedged toolkit cannot hold the slots (CWE-400).
            try:
                p.request("ping", {}, PING_TIMEOUT_S)
            except (_Deadline, _HostDown, _RpcError):
                if not self._stop.is_set():
                    log.warning("workspace tools: the toolkit did not answer a ping; restarting it")
                    p.kill()

    def _allow_restart(self):
        now = time.monotonic()
        with self._mu:
            self._restarts = [t for t in self._restarts if now - t < RESTART_WINDOW_S]
            if len(self._restarts) >= MAX_RESTARTS:
                return False
            self._restarts.append(now)
            return True

    def _set_state(self, s):
        with self._mu:
            self.state = s

    def ready(self):
        """Whether a child is running (a child that just exited is not ready, so tools stop being advertised)."""
        with self._mu:
            return self.state == "ready" and self.proc is not None and not self.proc.done.is_set()

    def describe(self):
        """The ``tools`` entry of the node's workspace capabilities (as the Go node's Describe)."""
        tools = [{"name": n, "write": toolkit.TOOLS[n].write} for n in toolkit.tool_names()
                 if not (toolkit.TOOLS[n].write and self.cfg["read_only"])]
        with self._mu:
            iso = self.isolated
        return {"toolkit": toolkit.NAME, "version": toolkit.VERSION, "manifest_sha256": toolkit.MANIFEST_SHA256,
                "read_only": self.cfg["read_only"], "network_isolated": iso, "tools": tools}

    def call(self, ws_id, tool, args, timeout, stop=None):
        """Run one tool in workspace ``ws_id``; return ``(is_error, structured, text)``.

        Precondition: the caller validated the tool and its path arguments and holds the workspace's lock.
        Raises WorkspaceError with a fixed code.
        """
        deadline = time.monotonic() + timeout
        if not self._sem.acquire(timeout=timeout):
            raise workspace.WorkspaceError("resource_exhausted", "too many tool calls at once")
        try:
            with self._mu:
                p, ok = self.proc, self.state == "ready"
            if p is None or not ok:
                raise workspace.WorkspaceError(*ERR_HOST_DOWN)
            try:
                raw = p.request("tools/call", {"name": tool, "arguments": args, "_meta": {META_WORKSPACE: ws_id}},
                                max(deadline - time.monotonic(), 0.001), stop)
            except _Deadline:
                self._note_timeout(p)
                raise workspace.WorkspaceError("deadline_exceeded", "the tool did not finish in time") from None
            except _RpcError as e:
                if e.code == -32602:
                    raise workspace.WorkspaceError("invalid_argument", "the toolkit refused the call") from None
                raise workspace.WorkspaceError("internal", "the toolkit refused the call") from None
            except _HostDown:
                raise workspace.WorkspaceError(*p.exit_err()) from None
            with self._mu:
                self._timeouts = 0
            return parse_tool_result(raw)
        finally:
            self._sem.release()

    def _note_timeout(self, p):
        """MAX_TIMEOUTS_IN_ROW timed-out calls in a row restart the child."""
        with self._mu:
            self._timeouts += 1
            restart = self._timeouts >= MAX_TIMEOUTS_IN_ROW and self.proc is p
            if restart:
                self._timeouts = 0
        if restart:
            log.warning("workspace tools: %d calls in a row timed out; restarting the toolkit", MAX_TIMEOUTS_IN_ROW)
            p.kill()

    def close(self):
        """Stop the child and the supervisor and remove the toolkit folder (idempotent)."""
        with self._mu:
            if self._closed:
                return
            self._closed = True
            self.state = "stopped"
            p, self.proc = self.proc, None
        self._stop.set()
        if p is not None:
            # Closing stdin lets the toolkit finish and exit; it is killed after 2 seconds.
            try:
                with p._wmu:
                    p.popen.stdin.close()
            except (OSError, ValueError):
                pass
            if not p.done.wait(2.0):
                p.kill()
                p.done.wait(10.0)
        self._sup.join(15.0)
        toolkit.remove_dir(self.kit_dir)


# ---- the workspace_tool command ----
def tool_timeout(call_timeout_s, timeout_ms):
    """Seconds one call may run: the command's ``timeout_ms`` when given, at least 1 s, never over ``call_timeout_s``."""
    limit = float(call_timeout_s)
    if isinstance(timeout_ms, bool) or not isinstance(timeout_ms, (int, float)) or timeout_ms <= 0:
        return limit
    return min(limit, max(MIN_TOOL_TIMEOUT_S, timeout_ms / 1000.0))


def valid_tool_path(p, root_ok, max_name=workspace.MAX_NAME_BYTES):
    """A path argument: ``""`` only when ``root_ok``, else a canonical portable path (``workspace.valid_path``) with no
    segment using the toolkit's reserved ``.p2p-tmp-`` prefix (CWE-22, CWE-41)."""
    if p == "":
        return root_ok
    if not workspace.valid_path(p, max_name):
        return False
    return not any(seg.startswith(".p2p-tmp-") for seg in p.split("/"))


def run_workspace_tool(host, manager, body, stop=None):
    """Check a verified ``workspace_tool`` command and run it; return the result fields.

    Args:
        host (ToolHost | None): the tool host, None when tools are off.
        manager (workspace.Manager): the project copies (its root and per-copy lock).
        body (dict): the command body. stop (threading.Event | None): the node's shutdown flag.
    Raises:
        WorkspaceError: the call did not run (refused, busy, timed out, toolkit down).
    Security: see the module header; logs carry the tool, workspace id, outcome and duration only (CWE-532).
    """
    if host is None:
        raise workspace.WorkspaceError("unavailable", "workspace tools are off on this node")
    wid = body.get("workspace_id")
    # SECURITY: '.'-prefixed folders are the node's own (copies being built, metadata, snapshot stores).
    if not isinstance(wid, str) or not WORKSPACE_ID_RE.fullmatch(wid):
        raise workspace.WorkspaceError("invalid_argument", "invalid workspace id")
    tool = body.get("tool")
    spec = toolkit.TOOLS.get(tool) if isinstance(tool, str) else None
    if spec is None:
        raise workspace.WorkspaceError("invalid_argument", "unknown tool")
    if spec.write and host.cfg["read_only"]:
        raise workspace.WorkspaceError("permission_denied", "this node runs workspace tools read-only")
    # SECURITY: snapshots live beside the workspace; kept only for copies whose life cycle this node manages (drop,
    # prune, refresh remove .snap-<id>), so none is left behind (NIST SI-12, CWE-459).
    if spec.copy_only and not workspace.ID_RE.fullmatch(wid):
        raise workspace.WorkspaceError("failed_precondition", "snapshots are kept for project copies only")
    args = body.get("arguments")
    if args is None:
        args = {}
    if not isinstance(args, dict):
        raise workspace.WorkspaceError("invalid_argument", "arguments must be an object")
    try:
        size = len(json.dumps(args, separators=(",", ":"), ensure_ascii=False).encode("utf-8", "surrogatepass"))
    except (TypeError, ValueError):
        size = MAX_TOOL_ARG_BYTES + 1
    if size > MAX_TOOL_ARG_BYTES:
        raise workspace.WorkspaceError("resource_exhausted", "the arguments are too large")
    for key in spec.path_args:
        if key not in args:
            continue  # the toolkit reports missing required arguments
        v = args[key]
        if not isinstance(v, str) or not valid_tool_path(v, key in spec.root_ok):
            raise workspace.WorkspaceError("invalid_argument", "invalid path in argument " + key)
    timeout = tool_timeout(host.cfg["call_timeout_s"], body.get("timeout_ms", 0))
    # SECURITY: lstat, so a link standing in for a workspace is refused (CWE-59).
    try:
        st = os.lstat(os.path.join(manager.root, wid))
    except OSError:
        st = None
    if st is None or not stat.S_ISDIR(st.st_mode):
        raise workspace.WorkspaceError("not_found", "no such workspace on this node")
    if not manager._lock(wid):
        raise workspace.WorkspaceError("unavailable", "the workspace is busy; retry shortly")
    start = time.monotonic()
    try:
        # NODE-SPEC 9.2 file history, project copies only: what the paths held before a write tool runs.
        # SECURITY: contents are read only to count lines and never kept (CWE-200).
        before = None
        if spec.write and file_history.enabled(wid):
            before = {p: file_history.state_of(manager.root, wid, p) for p in file_history.paths_of(tool, args)}
        is_error, structured, text = host.call(wid, tool, args, timeout, stop)
        if before is not None and not is_error:
            after = {p: file_history.state_of(manager.root, wid, p) for p in file_history.paths_of(tool, args)}
            # Recorded under the copy's lock, which every tool call, copy and drop holds (CWE-362).
            file_history.record(manager.root, wid, file_history.tool_changes(tool, args, before, after, structured))
    except workspace.WorkspaceError as e:
        log.info("workspace tool: %s in %s failed (%s) after %d ms", tool, wid, e.code,
                 (time.monotonic() - start) * 1000)
        raise
    finally:
        manager._unlock(wid)
    log.info("workspace tool: %s in %s: %s in %d ms", tool, wid, "tool error" if is_error else "ok",
             (time.monotonic() - start) * 1000)
    out = {"workspace_id": wid, "tool": tool, "is_error": is_error, "untrusted": True}
    if structured is not None:
        out["structured"] = structured
    else:
        out["text"] = text
    return out
