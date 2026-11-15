#!/usr/bin/env python3
"""Native end-to-end check of idle evaluation jobs (ADR-023 slices S2c and S2b; docs/commands/selftrain-e2e.md).

Purpose: the Go gateway half (selftrain.go) and the node half (Go: selftrain_eval.go, Python: selftrain_eval.py,
TypeScript: selftrain_eval.ts, Rust: selftrain_eval.rs, C++: selftrain_eval.cpp) are unit-tested against stand-ins of
each other. This script runs the real gateway against a real node (--node go, the default, --node python,
--node typescript, --node rust or --node cpp), as
plain processes on loopback (no Docker), with the test-only mock Ollama as the model backend, and checks the whole
path:

    node opts in and reports idle  ->  gateway sends a signed eval_job  ->  node runs 8 generations
    ->  gateway grades the answers and stores one score row  ->  admin pause switch

The mock Ollama echoes the prompt, so the expected score is 0 (or, by rare coincidence of the random numbers,
1 or 2) of 8. The check is about the wiring and the counts, not about model quality.

Real-model mode (added 2026-11-14, --ollama-url and --model): instead of the mock, the node talks to an Ollama the
caller already runs on this machine, with a model already installed there. The script loads the model if it is not
loaded yet (and unloads it again at the end, because the node's eval calls keep it loaded with keep_alive -1), and
any score from 0 to 8 is accepted, because a real model's quality is not what this check is about. The script never
pulls a model.

Inputs: none besides the checkout; --node, --cpp-bin, --timeout, --idle-after, --keep, --ollama-url, --model and
--expect-blocked (see the docs page).

Blocked mode (added 2026-11-14, --expect-blocked battery_unknown|user_input): one idle rule keeps its default and the
check becomes "the node never turns idle and nothing is sent". It is for machines where that reading is missing (the
TypeScript node on Windows has no battery reading) or where input is being made during the run (the PC batch moves
the mouse by zero pixels every few seconds to prove the real Windows input reading holds the node).
Idle-lost mode (added 2026-11-15, --expect-idle-lost window|user_input): the mock answers each prompt only after
--hang seconds, so the eval is still running when an idle condition turns false, and the check is that the node
stops it (`aborted` / `idle_lost`), the gateway counts it as aborted and stores no score. `window` gives the node one
time window that closes about 150 s after the settling period ends, so it runs on any machine. `user_input` keeps the
input rule at its default and, once the eval runs, this script makes a zero-pixel mouse move through the Windows
API (mouse_event), so it runs on Windows only, on a machine nobody is using during the settling period.
Outputs: PASS/FAIL lines and a summary on stdout; exit 0 when every check passed, 1 otherwise, 2 on a setup error.
Trust boundaries: everything listens on 127.0.0.1 with ephemeral ports. Keys and tokens are generated per run
with a CSPRNG, live in a 0700 temp folder and are never printed (CWE-532). No network access is needed beyond
`go build` resolving modules, `cargo build --locked` fetching the locked crates and CMake fetching the C++ node's
four pinned, SHA-256-checked dependencies when they are not cached yet.

Security notes:
  - SECURITY: subprocesses get argument lists, never a shell string (CWE-78).
  - SECURITY: the work folder is created by tempfile.mkdtemp (0700) and removed afterwards unless --keep is set.
  - SECURITY: child processes are always terminated in a finally block, so a failed run leaves no listener behind.
  - SECURITY: --ollama-url must be plain http on a loopback address with an explicit port and no path, user or
    query (allow-list, CWE-918: the script cannot be pointed at another machine), and --model must match a strict
    name pattern (CWE-20). The model must already be installed; nothing is pulled. The script refuses to start
    when the Ollama already has another model loaded, so the node cannot measure, pin or unload a model the
    caller is using for something else.
  - SECURITY: every child gets an environment built from scratch (child_env): PATH and, on Windows, only the system
    folder variable Winsock needs plus profile and temp variables pointed into the work folder (CWE-526: no keys or
    proxy settings from the caller's shell reach the children; nothing is written to the caller's real profile).
Windows (added 2026-11-12, PC batch st1): binaries get the .exe suffix, the children get SYSTEMROOT (without it every
socket call fails with WinError 10106), and the owner-only file mode check is reported as SKIP, because Windows guards
files with ACLs, not POSIX mode bits.
Dependencies: Python standard library; Go toolchain (to build the gateway and, for --node go, the node); the repo's
mock Ollama. --node python runs P2P-AI-Nodes/Python with this interpreter, which then needs the node's one
dependency (`cryptography`, see P2P-AI-Nodes/Python/requirements.txt). --node typescript needs Node.js 20 or newer
and the node's two development packages already installed (`npm ci` in P2P-AI-Nodes/TypeScript); this script never
downloads anything, and it compiles into the work folder, not into the checkout. --node rust needs the Rust toolchain;
it builds with `cargo build --locked` into the node's own (git-ignored) target folder and copies the binary into the
work folder. --node cpp needs CMake and a C++17 compiler; it configures and builds the node in the work folder (CMake
checks each downloaded dependency against its SHA-256 pin in CMakeLists.txt), or, with --cpp-bin, runs a p2pnode
binary the caller already built from this checkout (for machines that build the dependencies offline).
"""
from __future__ import annotations

import argparse
import datetime
import hashlib
import json
import os
import secrets
import shutil
import socket
import subprocess
import sys
import re
import tempfile
import time
import urllib.error
import urllib.parse
import urllib.request
from pathlib import Path
from types import SimpleNamespace

ROOT = Path(__file__).resolve().parents[1]
MODEL = "mock-model:1b"
# SECURITY: allow-list for --model (CWE-20): Ollama-style names such as qwen2.5:3b or library/llama3.2:1b only.
MODEL_NAME = re.compile(r"^[A-Za-z0-9][A-Za-z0-9._/-]{0,95}(:[A-Za-z0-9._-]{1,64})?$")
LOOPBACK_HOSTS = ("127.0.0.1", "localhost", "::1")
GATEWAY_ID = "selftrain-e2e"
# Windows runs a native binary only under its .exe name; elsewhere there is no suffix.
EXE = ".exe" if os.name == "nt" else ""


def child_env(work: Path, extra: dict) -> dict:
    """Build a child process environment from scratch.

    :param work: the run's private work folder (mkdtemp, 0700); HOME (and on Windows the profile and temp variables)
        point there, so no child reads or writes the caller's real profile.
    :param extra: the child's own settings (ports, keys of this run), added last.
    :returns: the environment dictionary for subprocess.Popen.

    SECURITY: only PATH is taken from the caller (CWE-526); keys, tokens and proxy variables of the caller's shell
    never reach a child. On Windows SYSTEMROOT is also passed: Winsock loads its providers from that folder, and
    without it every socket call fails (WinError 10106). It names a system folder, not a secret.
    """
    env = {"PATH": os.environ.get("PATH", ""), "HOME": str(work)}
    if os.name == "nt":
        env["SYSTEMROOT"] = os.environ.get("SYSTEMROOT", r"C:\Windows")
        for var in ("USERPROFILE", "APPDATA", "LOCALAPPDATA", "TEMP", "TMP"):
            env[var] = str(work)
    env.update(extra)
    return env


def free_port() -> int:
    """Return a loopback TCP port that was free a moment ago (ephemeral, so runs do not collide)."""
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        return s.getsockname()[1]


def http(url: str, method: str = "GET", key: str = "", timeout: float = 5.0, body: dict | None = None):
    """Do one loopback HTTP request. Returns (status, parsed JSON or None). Never raises on HTTP errors.

    body, when given, is sent as JSON (scripts/pull_heartbeat_e2e.py). SECURITY: url is always built by this script
    from 127.0.0.1 and a port it chose, or from --ollama-url after the loopback allow-list check (no SSRF surface).
    """
    data = json.dumps(body).encode() if body is not None else (b"" if method == "POST" else None)
    req = urllib.request.Request(url, method=method, data=data)
    if body is not None:
        req.add_header("Content-Type", "application/json")
    if key:
        req.add_header("Authorization", "Bearer " + key)
    try:
        with urllib.request.urlopen(req, timeout=timeout) as r:  # noqa: S310 - loopback URL built above
            raw = r.read(1 << 20)
            status = r.status
    except urllib.error.HTTPError as e:
        raw, status = e.read(1 << 20), e.code
    except (urllib.error.URLError, OSError):
        return 0, None
    try:
        return status, json.loads(raw)
    except ValueError:
        return status, None


def wait_for(what: str, cond, timeout: float, step: float = 0.5):
    """Poll cond() until it returns a truthy value or timeout seconds passed. Returns the value or None."""
    end = time.monotonic() + timeout
    while time.monotonic() < end:
        v = cond()
        if v:
            return v
        time.sleep(step)
    print(f"  (timed out after {timeout:.0f} s waiting for: {what})")
    return None


class Checks:
    """Collects PASS/FAIL lines; the summary line is what the test archive reads."""

    def __init__(self):
        self.passed = 0
        self.failed = 0
        self.skipped = 0

    def check(self, ok: bool, text: str) -> bool:
        print(("PASS: " if ok else "FAIL: ") + text, flush=True)
        if ok:
            self.passed += 1
        else:
            self.failed += 1
        return ok

    def skip(self, text: str) -> None:
        """Report a check that does not apply on this platform (counted apart, never as a pass)."""
        print("SKIP: " + text, flush=True)
        self.skipped += 1


def build(node: str, cpp_bin, work: Path):
    """Build the gateway and the node for --node from this checkout into `work`.

    Returns (gateway binary, node binary), or None after printing why the build failed (the caller exits 2). Shared
    with scripts/pull_heartbeat_e2e.py. SECURITY: argument lists only (CWE-78); Rust builds --locked and the C++
    build checks every dependency against its SHA-256 pin (SLSA, NIST SP 800-161).
    """
    args = SimpleNamespace(node=node, cpp_bin=cpp_bin)
    # 1. Build the binaries from this checkout (the Python node needs no build; the TypeScript node is compiled
    #    into the work folder with the compiler `npm ci` installed, so nothing is fetched and the checkout stays
    #    clean).
    ts_dir = ROOT / "P2P-AI-Nodes" / "TypeScript"
    if args.node == "typescript":
        tsc = ts_dir / "node_modules" / "typescript" / "bin" / "tsc"
        if shutil.which("node") is None or not tsc.is_file():
            print("--node typescript needs Node.js and `npm ci` run once in P2P-AI-Nodes/TypeScript", file=sys.stderr)
            return None
        r = subprocess.run(["node", str(tsc), "-p", str(ts_dir), "--outDir", str(work / "ts-node")],
                           cwd=ts_dir, capture_output=True, text=True)
        if r.returncode != 0:
            print((r.stdout + r.stderr)[-2000:], file=sys.stderr)
            return None
        # The compiled files are ES modules; without this marker Node.js would load them as CommonJS.
        (work / "ts-node" / "package.json").write_text('{"type": "module"}\n')
    gw_bin, node_bin = work / ("gateway" + EXE), work / ("p2pnode" + EXE)
    if args.node == "rust":
        rs_dir = ROOT / "P2P-AI-Nodes" / "Rust"
        if shutil.which("cargo") is None:
            print("--node rust needs the Rust toolchain (cargo)", file=sys.stderr)
            return None
        # --locked: exactly the reviewed Cargo.lock versions (SLSA, NIST SP 800-161); no shell (CWE-78).
        r = subprocess.run(["cargo", "build", "--locked", "--quiet", "--bin", "p2pnode"],
                           cwd=rs_dir, capture_output=True, text=True)
        if r.returncode != 0:
            print((r.stdout + r.stderr)[-2000:], file=sys.stderr)
            return None
        shutil.copy2(rs_dir / "target" / "debug" / ("p2pnode" + EXE), node_bin)
    if args.node == "cpp":
        if args.cpp_bin is not None:
            shutil.copy2(args.cpp_bin, node_bin)
        else:
            if shutil.which("cmake") is None:
                print("--node cpp needs CMake and a C++17 compiler (or --cpp-bin)", file=sys.stderr)
                return None
            # The build tree lives in the work folder, so the checkout stays clean. FetchContent checks every
            # dependency archive against its SHA-256 pin (SLSA, NIST SP 800-161); no shell (CWE-78).
            cpp_dir, cpp_build = ROOT / "P2P-AI-Nodes" / "CPP", work / "cpp-build"
            for argv in (["cmake", "-S", str(cpp_dir), "-B", str(cpp_build), "-DCMAKE_BUILD_TYPE=Release"],
                         ["cmake", "--build", str(cpp_build), "--config", "Release", "--target", "p2pnode"]):
                r = subprocess.run(argv, cwd=cpp_dir, capture_output=True, text=True)
                if r.returncode != 0:
                    print((r.stdout + r.stderr)[-2000:], file=sys.stderr)
                    return None
            exe = "p2pnode" + EXE
            # Single-config generators put the binary at the top; Visual Studio puts it under Release\.
            built = next((b for b in (cpp_build / exe, cpp_build / "Release" / exe) if b.is_file()), None)
            if built is None:
                print("the C++ build produced no p2pnode binary", file=sys.stderr)
                return None
            shutil.copy2(built, node_bin)
    builds = [(gw_bin, ROOT / "P2P-AI-Gateways" / "Go", "./cmd/gateway")]
    if args.node == "go":
        builds.append((node_bin, ROOT / "P2P-AI-Nodes" / "Go", "./cmd/p2pnode"))
    for out, cwd, pkg in builds:
        r = subprocess.run(["go", "build", "-o", str(out), pkg], cwd=cwd, capture_output=True, text=True)
        if r.returncode != 0:
            print(r.stderr[-2000:], file=sys.stderr)
            return None
    return gw_bin, node_bin


def node_command(node: str, node_bin: Path, work: Path, cfg_path: Path) -> tuple[list[str], dict]:
    """The argv and the from-scratch environment that start the --node implementation with cfg_path."""
    node_env = child_env(work, {})
    if node in ("go", "rust", "cpp"):
        if node != "go":
            node_env["P2P_NODE_GPU_PROBE"] = "0"  # no vendor tool is started on the test machine
        return [str(node_bin), "--config", str(cfg_path)], node_env
    if node == "typescript":
        node_env["P2P_NODE_GPU_PROBE"] = "0"
        return ["node", str(work / "ts-node" / "src" / "cli.js"), "--config", str(cfg_path)], node_env
    # The Python node runs from the checkout as a module; PYTHONPATH names only that folder.
    node_env.update({"PYTHONPATH": str(ROOT / "P2P-AI-Nodes" / "Python"), "P2P_NODE_GPU_PROBE": "0",
                     "PYTHONDONTWRITEBYTECODE": "1"})
    return [sys.executable, "-m", "p2pnode", "--config", str(cfg_path)], node_env


def loopback_ollama_url(raw: str) -> str | None:
    """Check --ollama-url against the allow-list and return it normalised (no trailing slash), or None.

    :param raw: the caller's value, for example http://127.0.0.1:11434.
    :returns: "http://<host>:<port>" when the scheme is http, the host is a loopback name or address, an explicit
        port is given and there is no user, path, query or fragment; None otherwise.

    SECURITY: allow-list check (CWE-918, CWE-20). The node sends its eval prompts and loads models through this URL,
    so it must stay on this machine.
    """
    try:
        u = urllib.parse.urlsplit(raw.strip())
        port = u.port
    except ValueError:
        return None
    if u.scheme != "http" or u.hostname not in LOOPBACK_HOSTS or port is None or u.username or u.password:
        return None
    if u.path not in ("", "/") or u.query or u.fragment:
        return None
    host = f"[{u.hostname}]" if ":" in u.hostname else u.hostname
    return f"http://{host}:{port}"


def ollama_loaded(ol_url: str) -> list[dict] | None:
    """Return the models a real Ollama reports as loaded (/api/ps), as dicts with name and digest, or None on error."""
    status, body = http(ol_url + "/api/ps")
    if status != 200 or not isinstance(body, dict):
        return None
    out = []
    for m in body.get("models") or []:
        if isinstance(m, dict):
            out.append({"name": str(m.get("name") or m.get("model") or ""), "digest": str(m.get("digest") or "").lower()})
    return out


def ollama_keep(ol_url: str, model: str, keep_alive: int, timeout: float) -> bool:
    """Load (keep_alive -1 or a positive number of seconds) or unload (0) a model with an empty /api/generate."""
    status, _ = http(ol_url + "/api/generate", "POST", timeout=timeout,
                     body={"model": model, "prompt": "", "keep_alive": keep_alive, "stream": False})
    return status == 200


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--node", choices=("go", "python", "typescript", "rust", "cpp"), default="go",
                    help="which node implementation runs against the Go gateway (default go)")
    ap.add_argument("--cpp-bin", type=Path, default=None,
                    help="with --node cpp: an already built p2pnode binary to run instead of building one")
    ap.add_argument("--timeout", type=int, default=180, help="seconds to wait for the first score (30-900, default 180)")
    ap.add_argument("--idle-after", type=int, default=60, help="the node's self_training.idle_after_s (60-600, default 60)")
    ap.add_argument("--keep", action="store_true", help="keep the work folder (logs, config, score file) and print its path")
    ap.add_argument("--ollama-url", default=None,
                    help="real-model mode: a loopback Ollama already running here, e.g. http://127.0.0.1:11434")
    ap.add_argument("--expect-blocked", choices=("battery_unknown", "user_input"), default=None,
                    help="blocked mode: keep this one idle rule at its default and check that the node is held by it")
    ap.add_argument("--model", default=None, help="real-model mode: an installed model to measure, e.g. qwen2.5:3b")
    ap.add_argument("--expect-idle-lost", choices=("window", "user_input"), default=None,
                    help="idle-lost mode: make this idle condition turn false while an eval runs and check it is stopped")
    ap.add_argument("--hang", type=int, default=40,
                    help="idle-lost mode: seconds the mock waits before each answer (20-120, default 40)")
    args = ap.parse_args()
    real = args.ollama_url is not None or args.model is not None
    if real:
        # Real-model mode needs both settings, each checked against its allow-list (see the module docstring).
        args.ollama_url = loopback_ollama_url(args.ollama_url or "")
        if args.ollama_url is None or not args.model or not MODEL_NAME.match(args.model):
            print("--ollama-url (http, loopback, explicit port) and --model (an Ollama model name) go together",
                  file=sys.stderr)
            return 2
    model = args.model if real else MODEL
    if args.expect_blocked and real:
        print("--expect-blocked runs with the mock only", file=sys.stderr)
        return 2
    lost = args.expect_idle_lost
    if lost and (real or args.expect_blocked or not 20 <= args.hang <= 120):
        print("--expect-idle-lost runs with the mock only, without --expect-blocked, and --hang must be 20-120",
              file=sys.stderr)
        return 2
    if lost == "user_input" and os.name != "nt":
        print("--expect-idle-lost user_input needs Windows (it makes the input through the Windows API)", file=sys.stderr)
        return 2
    if not 30 <= args.timeout <= 900 or not 60 <= args.idle_after <= 600:
        print("--timeout must be 30-900 and --idle-after 60-600", file=sys.stderr)
        return 2
    if shutil.which("go") is None:
        print("the Go toolchain is required", file=sys.stderr)
        return 2
    if args.cpp_bin is not None and (args.node != "cpp" or not args.cpp_bin.is_file()):
        print("--cpp-bin needs --node cpp and an existing file", file=sys.stderr)
        return 2

    work = Path(tempfile.mkdtemp(prefix="selftrain-e2e-"))  # SECURITY: 0700, unique
    procs: list[subprocess.Popen] = []
    logs = []
    c = Checks()
    loaded_by_us = False  # real-model mode: unload the model at the end only when this run loaded it
    try:
        # 1. Build the binaries from this checkout (build() below).
        built = build(args.node, args.cpp_bin, work)
        if built is None:
            return 2
        gw_bin, node_bin = built

        # 2. Per-run secrets (never printed) and ports.
        admin, enroll, signing = (secrets.token_hex(24) for _ in range(3))
        gw_port, node_port, ol_port, st_port = free_port(), free_port(), free_port(), free_port()
        token_file = work / "enroll.token"
        token_file.write_text(enroll)
        token_file.chmod(0o600)

        def start(name: str, argv: list[str], env: dict, cwd: Path) -> subprocess.Popen:
            log = open(work / f"{name}.log", "wb")
            logs.append(log)
            p = subprocess.Popen(argv, cwd=cwd, env=env, stdin=subprocess.DEVNULL, stdout=log, stderr=subprocess.STDOUT)
            procs.append(p)
            return p

        # 3. The model backend: the mock Ollama on loopback (test-only stand-in; it echoes the prompt), or in
        #    real-model mode the caller's own Ollama with the named model loaded.
        digest = hashlib.sha256(MODEL.encode()).hexdigest()  # the mock's stand-in digest for its model
        if real:
            ol_url = args.ollama_url
            if not wait_for("Ollama", lambda: http(ol_url + "/api/version")[0] == 200, 20):
                return 2
            status, tags = http(ol_url + "/api/tags", timeout=15)
            names = {str(m.get("name") or m.get("model")) for m in ((tags or {}).get("models") or []) if isinstance(m, dict)}
            if status != 200 or model not in names:
                print(f"the model {model} is not installed in that Ollama (this script never pulls)", file=sys.stderr)
                return 2
            running = ollama_loaded(ol_url)
            if running is None:
                print("that Ollama did not answer /api/ps", file=sys.stderr)
                return 2
            # SECURITY: refuse when something else is loaded, so the run cannot measure, pin or unload it.
            others = [m["name"] for m in running if m["name"] != model]
            if others:
                print(f"another model is loaded in that Ollama ({len(others)}); unload it or wait, then run again",
                      file=sys.stderr)
                return 2
            if not running:
                print(f"loading {model} (this can take a few minutes on a CPU)")
                loaded_by_us = ollama_keep(ol_url, model, 900, 600)
                if not loaded_by_us:
                    print(f"loading {model} failed", file=sys.stderr)
                    return 2
            running = ollama_loaded(ol_url) or []
            digest = next((m["digest"] for m in running if m["name"] == model), "")
            if len(digest) != 64:
                print("that Ollama did not report a 64-digit digest for the loaded model", file=sys.stderr)
                return 2
        else:
            ol_env = child_env(work, {"PYTHONPATH": str(ROOT / "P2P-AI-Nodes" / "Python"), "MOCK_OLLAMA_MODELS": MODEL,
                                      "MOCK_OLLAMA_PORT": str(ol_port), "MOCK_OLLAMA_HOST": "127.0.0.1",
                                      # Idle-lost mode: a slow answer keeps the eval running (deploy/mock_ollama.py).
                                      "MOCK_OLLAMA_HANG_S": str(args.hang if lost else 0)})
            start("mock-ollama", [sys.executable, str(ROOT / "deploy" / "mock_ollama.py")], ol_env, ROOT / "deploy")
            ol_url = f"http://127.0.0.1:{ol_port}"
            if not wait_for("mock Ollama", lambda: http(ol_url + "/api/version")[0] == 200, 20):
                return 2

        # 4. Gateway with node attachment and idle evaluations on. The environment is built from scratch, so
        #    nothing from the caller's shell (keys, proxies) reaches the process.
        gw_env = child_env(work, {
                  "GATEWAY_LISTEN": f"127.0.0.1:{gw_port}", "GATEWAY_ID": GATEWAY_ID,
                  "GATEWAY_ADMIN_KEY": admin, "GATEWAY_ENROLL_TOKEN": enroll, "GATEWAY_SIGNING_KEY": signing,
                  "GATEWAY_NODE_LISTEN": f"127.0.0.1:{node_port}",
                  "GATEWAY_NODE_KEY_FILE": str(work / "gateway-node.key"),
                  "GATEWAY_NODE_PUBKEY_FILE": str(work / "gateway_public_key_hex"),
                  "GATEWAY_ATTACHMENT_DIR": str(work / "attachments"), "GATEWAY_WORKSPACE_DIR": str(work / "workspaces"),
                  "GATEWAY_SELF_TRAINING": "true"})
        gw = start("gateway", [str(gw_bin)], gw_env, work)
        gw_url = f"http://127.0.0.1:{gw_port}"
        if not wait_for("gateway health", lambda: http(gw_url + "/health")[0] == 200 or gw.poll() is not None, 30) or gw.poll() is not None:
            print("the gateway did not start; see gateway.log with --keep", file=sys.stderr)
            return 2
        pub = wait_for("gateway public key file", lambda: (work / "gateway_public_key_hex").exists() and (work / "gateway_public_key_hex").read_text().strip(), 10)
        if not pub:
            return 2
        st_url = gw_url + "/v1/experimental/self-training"
        status, view = http(st_url, key=admin)
        c.check(status == 200 and view and view.get("enabled") is True and view.get("total") == 0 and view.get("score_trust") == "trusted",
                "gateway: self-training is on, the score store is empty, only trusted nodes are measured")
        c.check(http(st_url)[0] == 401, "gateway: the score view needs a key")

        # 5. Node, opted in for eval jobs. The cloud runner has no battery reading and no GPU figure, so the two
        #    rules that depend on them are relaxed here (documented node settings, not a bypass of the gate). The
        #    user-input rule is relaxed too: on Windows the nodes read the last keyboard or mouse input
        #    (GetLastInputInfo), and someone working at the test machine would hold the node in "user_input" for
        #    the whole run (seen on the PC, 2026-11-12). The node unit tests cover that rule with fixed readings.
        cfg = {"node_name": "e2e-node", "gateway_url": f"http://127.0.0.1:{node_port}", "gateway_id": GATEWAY_ID,
               "gateway_public_key_hex": pub, "identity_key_file": str(work / "node.key"), "enroll_token_file": str(token_file),
               "ollama_url": ol_url, "heartbeat_interval_s": 1, "status_listen": f"127.0.0.1:{st_port}",
               "max_cpu_util_pct": 100, "max_ram_util_pct": 100, "hardware": {"cpu_cores": 4, "ram_gb": 16},
               # SECURITY: only this run's model is allowed; auto_load stays off, so the node loads nothing itself.
               "allowed_models": [model], "auto_load": False,
               "self_training": {"enabled": True, "kinds": ["eval"], "idle_after_s": args.idle_after,
                                 # --expect-blocked puts back the default (True / True) of the one rule under test.
                                 "never_on_battery": args.expect_blocked == "battery_unknown",
                                 "allow_gpu_with_loaded_models": True,
                                 "require_no_user_input": args.expect_blocked == "user_input"}}
        window_end = None
        if lost == "window":
            # One local-time window from a minute ago until about 150 s after the settling period ends (room for a node that
            # starts slowly, such as the Go node on the PC), rounded up to
            # the next whole minute (the nodes read windows by the minute). Midnight wrap is allowed by every node.
            now = datetime.datetime.now().replace(second=0, microsecond=0)
            window_end = now + datetime.timedelta(minutes=1 + (time.localtime().tm_sec + args.idle_after + 150) // 60)
            begin = now - datetime.timedelta(minutes=1)
            cfg["self_training"]["windows"] = [f"{begin:%H:%M}-{window_end:%H:%M}"]
        if lost == "user_input":
            cfg["self_training"]["require_no_user_input"] = True
        (work / "node.json").write_text(json.dumps(cfg))
        (work / "node.json").chmod(0o600)
        node_argv, node_env = node_command(args.node, node_bin, work, work / "node.json")
        node = start("node", node_argv, node_env, work)
        node_status = f"http://127.0.0.1:{st_port}/status"

        def node_st():
            _, s = http(node_status)
            return (s or {}).get("self_training") or {}

        # Up to 120 s for the first status: the Go node on the PC answered its status only after about 30 s against a
        # real Ollama (batch st5, 2026-11-14) and after about a minute with the mock (batch st6, 2026-11-15). The settling
        # period counts from the node's own start, so a late first reading still falls inside it.
        # Wait for the node's first idle reading, not only its first status: before it, a node's status page shows
        # "not idle" with no reason (the TypeScript node under load, cloud run 2026-11-15), which says nothing yet.
        def first_reading():
            s = node_st()
            return s if s.get("enabled") and (s.get("idle_blocked_by") or s.get("idle_ready")) else None

        first = wait_for("node status", first_reading, 120)
        if not first:
            first = node_st() or None  # no reading in time: the check below shows what the node reported
        # Some nodes (TypeScript) list "settling" only when nothing else holds them, so in blocked mode the rule
        # under test may be the reason shown instead.
        # In idle-lost user_input mode the node may still be held by input made just before the run (the previous run's
        # mouse moves, PC batch st6), which is also "not idle yet".
        held = ("settling", args.expect_blocked) if args.expect_blocked else (
            ("settling", "user_input") if lost == "user_input" else ("settling",))
        settling = bool(first) and first.get("idle_ready") is False and any(h in (first.get("idle_blocked_by") or []) for h in held)
        if real and first and first.get("idle_ready") is False:
            # Against a real Ollama the first status can come before the node's first idle check, with no reason
            # listed yet (Python node, PC batch st5); "not idle" is what matters here, the reason is checked in mock mode.
            settling = True
        # On a failure the node's own reasons are shown (fixed tokens such as "user_input", never free text).
        c.check(settling, "node: opted in, not idle yet right after start (settling)"
                + ("" if settling else f" [node reports: {(first or {}).get('idle_blocked_by')}]"))
        _, view = http(st_url, key=admin)
        c.check(bool(view) and view["counters"]["sent"] == 0, "gateway: no eval is sent while the node is still settling")

        if lost:
            # 6c. Idle-lost mode (--expect-idle-lost, added 2026-11-15): the eval must start, then stop with
            #     aborted / idle_lost once the condition turns false, and nothing may be stored.
            def sent():
                _, v = http(st_url, key=admin)
                return v if v and v["counters"]["sent"] >= 1 and v.get("in_flight") == 1 else None

            view = wait_for("eval sent", sent, args.timeout)
            c.check(bool(view), "gateway: an eval is sent and running once the node turned idle")
            if view and window_end is not None:
                c.check(datetime.datetime.now() < window_end, "the eval started before the time window closed")
            if view and lost == "user_input":
                import ctypes  # Windows only (checked above); standard library
                time.sleep(3)
                # SECURITY: a zero-pixel relative mouse move (MOUSEEVENTF_MOVE = 1, dx = dy = 0): it updates the
                # system's last-input time and moves, clicks and types nothing.
                for _ in range(3):
                    ctypes.windll.user32.mouse_event(1, 0, 0, 0, 0)
                    time.sleep(1)
            limit = args.hang * 8 + 60
            if window_end is not None:
                limit = max(30, int((window_end - datetime.datetime.now()).total_seconds())) + 60

            def ended():
                _, v = http(st_url, key=admin)
                return v if v and v.get("in_flight") == 0 and v["counters"]["sent"] >= 1 else None

            view = wait_for("eval stopped", ended, limit) if view else None
            if window_end is not None and view:
                c.check(datetime.datetime.now() >= window_end - datetime.timedelta(seconds=5),
                        "the eval ran until the time window closed")
            counters = (view or {}).get("counters") or {}
            c.check(bool(view) and counters.get("aborted") == 1 and counters.get("completed") == 0,
                    f"gateway: the eval was stopped and counted as aborted [counters: {counters}]")
            c.check(bool(view) and view.get("total") == 0, "gateway: no score row was stored for the stopped eval")
            _, stats = http(ol_url + "/mock/stats")
            served = ((stats or {}).get("generations") or {}).get(MODEL, -1)
            c.check(0 <= served < 8, f"backend: the eval did not run all 8 generations ({served} started)")
            token = "outside_windows" if lost == "window" else "user_input"
            # The node may list only idle_work for a moment while the stopped eval winds down (Python node on the PC,
            # batch st6), so poll briefly for the reason under test.
            st = wait_for("node reason", lambda: (lambda s: s if token in (s.get("idle_blocked_by") or []) else None)(node_st()),
                          20) or node_st()
            if lost == "window":
                c.check(st.get("idle_ready") is False and token in (st.get("idle_blocked_by") or []),
                        f"node: not idle afterwards, held by {token} [node reports: {st.get('idle_blocked_by')}]")
            time.sleep(2)  # let the node write its log line
            node_log = (work / "node.log").read_text(errors="replace")
            c.check("idle_lost" in node_log, "node log: the eval ended with the outcome idle_lost")
        elif args.expect_blocked:
            # 6b. Blocked mode (--expect-blocked, added 2026-11-14): the one rule under test keeps its default, so on
            #     a machine where that reading is missing (battery_unknown) or someone is using it (user_input) the
            #     node must never report idle and the gateway must send nothing, even after the settling period.
            token = args.expect_blocked
            time.sleep(args.idle_after + 20)
            st = node_st()
            blocked_by = st.get("idle_blocked_by") or []
            c.check(st.get("idle_ready") is False and token in blocked_by,
                    f"node: still not idle after the settling period, held by {token} [node reports: {blocked_by}]")
            _, view = http(st_url, key=admin)
            c.check(bool(view) and view["counters"]["sent"] == 0 and view.get("total") == 0,
                    "gateway: no eval was sent to the held node and no score was stored")
        else:
            # 6. After idle_after_s the node reports idle and the gateway sends one eval_job.
            t0 = time.monotonic()

            def scored():
                _, v = http(st_url, key=admin)
                return v if v and v.get("total") == 1 else None

            view = wait_for("first score", lambda: scored() or (node.poll() is not None and {"dead": True}), args.timeout)
            if not view or view.get("dead"):
                c.check(False, "gateway: a score row appears after the node turned idle"
                        f" [node reports: {node_st().get('idle_blocked_by') if node.poll() is None else 'exited'}]")
            else:
                row = view["scores"][0]
                c.check(time.monotonic() - t0 >= args.idle_after - 15, "the eval was not sent before the settling period ended")
                c.check(row["model_digest"] == digest and row["model"] == model and row["trust"] == "trusted", "score row: the loaded model's digest and name, trust level trusted")
                if real:
                    c.check(row["runs"] == 1 and row["tasks"] == 8 and 0 <= row["passed"] <= 8, f"score row: 1 run, 8 tasks graded, {row['passed']} passed ({model})")
                else:
                    c.check(row["runs"] == 1 and row["tasks"] == 8 and 0 <= row["passed"] <= 2, f"score row: 1 run, 8 tasks graded, {row['passed']} passed (the mock echoes the prompt)")
                c.check(set(row["by_category"]) == {"arith", "string", "json", "code"}, "score row: all four task categories counted")
                c.check(view["counters"]["sent"] == 1 and view["counters"]["completed"] == 1 and view["in_flight"] == 0, "gateway counters: 1 sent, 1 completed, none in flight")
                if real:
                    c.skip("backend: generation count (a real Ollama keeps no counter)")
                else:
                    _, stats = http(ol_url + "/mock/stats")
                    c.check(bool(stats) and stats["generations"].get(MODEL) == 8, "backend: exactly 8 generations were run")
                st = node_st()
                c.check(st.get("minutes_used_today", 0) > 0, "node: the eval's time is booked against max_minutes_per_day")
                score_file = work / "workspaces" / "selftrain" / "scores.json"
                text = score_file.read_text() if score_file.exists() else ""
                c.check(bool(text) and "What is" not in text and "echo:" not in text and "e2e-node" not in text,
                        "score file: counts only (no prompt, no answer, no node name)")
                if os.name == "nt":
                    c.skip("score file: owner-only mode (Windows guards files with ACLs, not POSIX mode bits)")
                else:
                    c.check(not text or (score_file.stat().st_mode & 0o777) == 0o600, "score file: owner-only (0600)")

                # 7. Not again inside the interval, and the admin pause switch.
                time.sleep(8)
                _, view = http(st_url, key=admin)
                c.check(bool(view) and view["counters"]["sent"] == 1, "gateway: the same model is not measured again inside the interval")
                status, body = http(gw_url + "/v1/admin/self-training/pause", "POST", admin)
                _, view = http(st_url, key=admin)
                c.check(status == 200 and bool(body) and body.get("paused") is True and bool(view) and view.get("paused") is True, "admin: pause is accepted and shown")
                c.check(http(gw_url + "/v1/admin/self-training/resume", "POST", "not-the-admin-key")[0] in (401, 403), "admin: resume without the admin key is refused")
                status, _ = http(gw_url + "/v1/admin/self-training/resume", "POST", admin)
                _, view = http(st_url, key=admin)
                c.check(status == 200 and bool(view) and view.get("paused") is False, "admin: resume is accepted and shown")
        c.check(gw.poll() is None and node.poll() is None, "gateway and node are still running at the end")
    finally:
        for p in procs:
            if p.poll() is None:
                p.terminate()
        for p in procs:
            try:
                p.wait(timeout=10)
            except subprocess.TimeoutExpired:
                p.kill()
        for log in logs:
            log.close()
        if loaded_by_us:
            # The eval's calls set keep_alive -1, so the model would stay in memory for good: unload what we loaded.
            print(f"unloading {model}: " + ("done" if ollama_keep(args.ollama_url, model, 0, 60) else "failed, unload it by hand"))
        if args.keep:
            print(f"work folder kept: {work}")
        else:
            shutil.rmtree(work, ignore_errors=True)
    tail = f", {c.skipped} skipped" if c.skipped else ""
    label = f"{args.node} node" + (f", real model {model}" if real else "") + (f", expect blocked by {args.expect_blocked}" if args.expect_blocked else "") + (f", expect idle_lost by {lost}" if lost else "")
    print(f"selftrain-e2e ({label}): {c.passed} passed, {c.failed} failed{tail}")
    return 0 if c.failed == 0 and c.passed > 0 else 1


if __name__ == "__main__":
    sys.exit(main())
