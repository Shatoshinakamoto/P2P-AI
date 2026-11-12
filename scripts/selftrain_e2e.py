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

Inputs: none besides the checkout; --node, --cpp-bin, --timeout, --idle-after and --keep (see the docs page).
Outputs: PASS/FAIL lines and a summary on stdout; exit 0 when every check passed, 1 otherwise, 2 on a setup error.
Trust boundaries: everything listens on 127.0.0.1 with ephemeral ports. Keys and tokens are generated per run
with a CSPRNG, live in a 0700 temp folder and are never printed (CWE-532). No network access is needed beyond
`go build` resolving modules, `cargo build --locked` fetching the locked crates and CMake fetching the C++ node's
four pinned, SHA-256-checked dependencies when they are not cached yet.

Security notes:
  - SECURITY: subprocesses get argument lists, never a shell string (CWE-78).
  - SECURITY: the work folder is created by tempfile.mkdtemp (0700) and removed afterwards unless --keep is set.
  - SECURITY: child processes are always terminated in a finally block, so a failed run leaves no listener behind.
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
import hashlib
import json
import os
import secrets
import shutil
import socket
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.request
from pathlib import Path
from types import SimpleNamespace

ROOT = Path(__file__).resolve().parents[1]
MODEL = "mock-model:1b"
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
    from 127.0.0.1 and a port it chose (no SSRF surface).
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


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--node", choices=("go", "python", "typescript", "rust", "cpp"), default="go",
                    help="which node implementation runs against the Go gateway (default go)")
    ap.add_argument("--cpp-bin", type=Path, default=None,
                    help="with --node cpp: an already built p2pnode binary to run instead of building one")
    ap.add_argument("--timeout", type=int, default=180, help="seconds to wait for the first score (30-900, default 180)")
    ap.add_argument("--idle-after", type=int, default=60, help="the node's self_training.idle_after_s (60-600, default 60)")
    ap.add_argument("--keep", action="store_true", help="keep the work folder (logs, config, score file) and print its path")
    args = ap.parse_args()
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

        # 3. Mock Ollama on loopback (test-only stand-in; it echoes the prompt).
        ol_env = child_env(work, {"PYTHONPATH": str(ROOT / "P2P-AI-Nodes" / "Python"), "MOCK_OLLAMA_MODELS": MODEL,
                                  "MOCK_OLLAMA_PORT": str(ol_port), "MOCK_OLLAMA_HOST": "127.0.0.1"})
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
               "self_training": {"enabled": True, "kinds": ["eval"], "idle_after_s": args.idle_after,
                                 "never_on_battery": False, "allow_gpu_with_loaded_models": True,
                                 "require_no_user_input": False}}
        (work / "node.json").write_text(json.dumps(cfg))
        (work / "node.json").chmod(0o600)
        node_argv, node_env = node_command(args.node, node_bin, work, work / "node.json")
        node = start("node", node_argv, node_env, work)
        node_status = f"http://127.0.0.1:{st_port}/status"

        def node_st():
            _, s = http(node_status)
            return (s or {}).get("self_training") or {}

        first = wait_for("node status", lambda: node_st() if node_st().get("enabled") else None, 30)
        settling = bool(first) and first.get("idle_ready") is False and "settling" in (first.get("idle_blocked_by") or [])
        # On a failure the node's own reasons are shown (fixed tokens such as "user_input", never free text).
        c.check(settling, "node: opted in, not idle yet right after start (settling)"
                + ("" if settling else f" [node reports: {(first or {}).get('idle_blocked_by')}]"))
        _, view = http(st_url, key=admin)
        c.check(bool(view) and view["counters"]["sent"] == 0, "gateway: no eval is sent while the node is still settling")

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
            digest = hashlib.sha256(MODEL.encode()).hexdigest()  # the mock's stand-in digest for the model
            c.check(time.monotonic() - t0 >= args.idle_after - 15, "the eval was not sent before the settling period ended")
            c.check(row["model_digest"] == digest and row["model"] == MODEL and row["trust"] == "trusted", "score row: the loaded model's digest and name, trust level trusted")
            c.check(row["runs"] == 1 and row["tasks"] == 8 and 0 <= row["passed"] <= 2, f"score row: 1 run, 8 tasks graded, {row['passed']} passed (the mock echoes the prompt)")
            c.check(set(row["by_category"]) == {"arith", "string", "json", "code"}, "score row: all four task categories counted")
            c.check(view["counters"]["sent"] == 1 and view["counters"]["completed"] == 1 and view["in_flight"] == 0, "gateway counters: 1 sent, 1 completed, none in flight")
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
        if args.keep:
            print(f"work folder kept: {work}")
        else:
            shutil.rmtree(work, ignore_errors=True)
    tail = f", {c.skipped} skipped" if c.skipped else ""
    print(f"selftrain-e2e ({args.node} node): {c.passed} passed, {c.failed} failed{tail}")
    return 0 if c.failed == 0 and c.passed > 0 else 1


if __name__ == "__main__":
    sys.exit(main())
