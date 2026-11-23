#!/usr/bin/env python3
"""Real-stack check of the shell-session toolkit: Go gateway, Go node and sandbox runner together.

Purpose: the gateway tools (P2P-AI-Gateways/Go/internal/gateway/shell_session_tools.go) are unit-tested against a
fake node, and the runner half (P2P-AI-Nodes/Go/internal/sandbox/session.go) against a test client
(scripts/sandbox-session-e2e.sh). This script runs the three real parts together and calls the tools the way a
client does (docs/commands/shell-session-stack-e2e.md, docs/features/shell-session-tools.md):

    gateway (native, loopback) <- node (native, Go) -> runner (Docker: no network, read-only, non-root, PID 1)

Checks: the six tools are listed; a Python HTTP server and a client in the same session talk over the runner's
loopback; a session process cannot reach the internet; a REPL answers through process_write; run_command is refused
while the session holds the runner; hostile arguments are refused before anything is sent; process_stop,
process_list and session_close work; after the close the runner takes a job again and a later call has no session.

Inputs: the checkout; --image, --no-build, --keep (see the docs page). No environment variable is read.
Outputs: PASS/FAIL lines, a summary line and exit 0 (all passed), 1 (a check failed) or 2 (setup error).
Trust boundaries: the gateway, the node and the mock Ollama listen on 127.0.0.1 with ephemeral ports. The runner
container has no network; only its Unix socket directory and the gateway's public key (read-only) are mounted.

Security notes:
  - SECURITY: keys and tokens are generated per run with a CSPRNG (secrets), live in a 0700 mkdtemp folder and are
    never printed (CWE-532, CWE-798). The work folder and the container are removed unless --keep.
  - SECURITY: subprocesses get argument lists, never a shell string (CWE-78); every child gets an environment built
    from scratch, PATH and HOME only (CWE-526).
  - SECURITY: the runner starts with the production hardening of deploy/peer-node/compose.yml: --network none,
    --read-only, --cap-drop ALL, no-new-privileges, non-root user, limits, tmpfs workspace (CIS Docker 5.x).
  - SECURITY: GATEWAY_EXEC=all applies to this throw-away loopback gateway only, whose keys exist for one run.
Dependencies: Python standard library; Go toolchain (builds the gateway and the node from this checkout); Docker
(runs the runner image built from deploy/Dockerfile.sandbox); Node.js 22.13+ for the node's workspace tool host;
the repo's test-only mock Ollama (deploy/mock_ollama.py). Linux only (Unix socket shared with a container).
"""
from __future__ import annotations

import argparse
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

# Container engine: docker or podman, from P2P_CONTAINER_ENGINE (docs/features/container-engines.md).
# SECURITY: container_engine.choose() returns one of two fixed command names, never text from the environment
# (CWE-78, CWE-88).
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import container_engine  # noqa: E402


def ctr() -> str:
    """The container engine command to run ("docker" or "podman"); Docker when neither is installed."""
    return container_engine.choose(fallback="docker")


ROOT = Path(__file__).resolve().parents[1]
GATEWAY_ID = "shell-session-e2e"
RUNNER_UID, RUNNER_GID = 10002, 10001  # the runner's user in deploy/peer-node/compose.yml


def child_env(work: Path, extra: dict) -> dict:
    """Return a child environment built from scratch: PATH and HOME (the work folder) plus extra.

    SECURITY: nothing else from the caller's shell (keys, tokens, proxies) reaches a child (CWE-526).
    """
    env = {"PATH": os.environ.get("PATH", ""), "HOME": str(work)}
    if os.name == "nt":
        # Windows programs (Python, Go) do not start without SystemRoot, and need a temp folder; the temp folder is
        # the private work folder, so nothing from the caller's own temp is shared (added 2026-11-17).
        env.update({k: os.environ[k] for k in ("SystemRoot", "SystemDrive") if k in os.environ})
        env.update({"TEMP": str(work), "TMP": str(work), "USERPROFILE": str(work)})
    env.update(extra)
    return env


def free_port() -> int:
    """Return a loopback TCP port that was free a moment ago."""
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        return s.getsockname()[1]


def call(base: str, method: str, path: str, key: str = "", body=None, raw: bytes | None = None,
         ctype: str = "application/json", timeout: float = 90.0):
    """Do one loopback HTTP request; returns (status, parsed JSON or {}, text). Never raises on HTTP errors.

    SECURITY: base is always http://127.0.0.1:<port chosen here> (no SSRF surface).
    """
    data = raw if raw is not None else (json.dumps(body).encode() if body is not None else (b"" if method == "POST" else None))
    req = urllib.request.Request(base + path, method=method, data=data)
    if key:
        req.add_header("Authorization", "Bearer " + key)
    if data is not None:
        req.add_header("Content-Type", ctype)
    try:
        with urllib.request.urlopen(req, timeout=timeout) as r:  # noqa: S310 - loopback URL built above
            status, out = r.status, r.read(4 << 20)
    except urllib.error.HTTPError as e:
        status, out = e.code, e.read(4 << 20)
    except (urllib.error.URLError, OSError) as e:
        return 0, {}, str(e)
    text = out.decode("utf-8", "replace")
    try:
        return status, json.loads(text), text
    except ValueError:
        return status, {}, text


def wait_for(what: str, cond, timeout: float, step: float = 0.5):
    """Poll cond() until it returns a truthy value or timeout seconds passed; returns the value or None."""
    end = time.monotonic() + timeout
    while time.monotonic() < end:
        v = cond()
        if v:
            return v
        time.sleep(step)
    print(f"  (timed out after {timeout:.0f} s waiting for: {what})", flush=True)
    return None


class Checks:
    """Collects PASS/FAIL lines; the summary line is what the test archive reads."""

    def __init__(self):
        self.passed = self.failed = 0

    def check(self, ok: bool, text: str, detail="") -> bool:
        # SECURITY: details are tool results of this throw-away run (no keys); cut to keep logs small.
        print(("PASS: " if ok else "FAIL: ") + text + ("" if ok or not detail else f"  [{str(detail)[:400]}]"), flush=True)
        if ok:
            self.passed += 1
        else:
            self.failed += 1
        return ok


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--image", default="p2p-ai/sandbox:dev", help="runner image (default p2p-ai/sandbox:dev)")
    ap.add_argument("--no-build", action="store_true", help="use the image as it is (default: build it first)")
    ap.add_argument("--keep", action="store_true", help="keep the work folder and the runner container")
    args = ap.parse_args()
    if sys.platform != "linux":
        print("Linux only: the node shares a Unix socket with the runner container", file=sys.stderr)
        return 2
    for tool in ("go", ctr()):
        if shutil.which(tool) is None:
            print(f"{tool} is required", file=sys.stderr)
            return 2
    node_js = shutil.which("node")
    if node_js is None:
        print("Node.js 22.13+ is required (the node's workspace tool host)", file=sys.stderr)
        return 2

    work = Path(tempfile.mkdtemp(prefix="shell-session-e2e-"))  # SECURITY: 0700, unique (CWE-377)
    name = f"p2p-shell-session-e2e-{os.getpid()}"
    procs, logs = [], []
    c = Checks()
    try:
        # 1. Build the gateway, the node and (unless --no-build) the runner image from this checkout.
        gw_bin, node_bin = work / "gateway", work / "p2pnode"
        for out, cwd, pkg in ((gw_bin, ROOT / "P2P-AI-Gateways" / "Go", "./cmd/gateway"),
                              (node_bin, ROOT / "P2P-AI-Nodes" / "Go", "./cmd/p2pnode")):
            r = subprocess.run(["go", "build", "-o", str(out), pkg], cwd=cwd, capture_output=True, text=True)
            if r.returncode != 0:
                print(r.stderr[-2000:], file=sys.stderr)
                return 2
        if not args.no_build:
            r = subprocess.run([ctr(), "build", "-q", "-f", str(ROOT / "deploy" / "Dockerfile.sandbox"), "-t", args.image,
                                str(ROOT)], capture_output=True, text=True)
            if r.returncode != 0:
                print(r.stderr[-2000:], file=sys.stderr)
                return 2

        # 2. Per-run secrets (never printed) and ports.
        admin, enroll, signing = (secrets.token_hex(24) for _ in range(3))
        gw_port, node_port, ol_port, st_port = free_port(), free_port(), free_port(), free_port()
        (work / "enroll.token").write_text(enroll)
        (work / "enroll.token").chmod(0o600)

        def start(label: str, argv: list[str], env: dict) -> subprocess.Popen:
            log = open(work / f"{label}.log", "wb")
            logs.append(log)
            p = subprocess.Popen(argv, cwd=work, env=env, stdin=subprocess.DEVNULL, stdout=log, stderr=subprocess.STDOUT)
            procs.append(p)
            return p

        # 3. Test-only mock Ollama on loopback (the node needs a model backend to attach).
        start("mock-ollama", [sys.executable, str(ROOT / "deploy" / "mock_ollama.py")],
              child_env(work, {"PYTHONPATH": str(ROOT / "P2P-AI-Nodes" / "Python"), "MOCK_OLLAMA_MODELS": "mock-model:1b", "MOCK_OLLAMA_PORT": str(ol_port),
                               "MOCK_OLLAMA_HOST": "127.0.0.1"}))
        ol = f"http://127.0.0.1:{ol_port}"
        if not wait_for("mock Ollama", lambda: call(ol, "GET", "/api/version", timeout=2)[0] == 200, 20):
            return 2

        # 4. Gateway with project copies, sandbox tools and the shell-session toolkit on.
        gw = start("gateway", [str(gw_bin)], child_env(work, {
            "GATEWAY_LISTEN": f"127.0.0.1:{gw_port}", "GATEWAY_ID": GATEWAY_ID, "GATEWAY_ADMIN_KEY": admin,
            "GATEWAY_ENROLL_TOKEN": enroll, "GATEWAY_SIGNING_KEY": signing,
            "GATEWAY_NODE_LISTEN": f"127.0.0.1:{node_port}", "GATEWAY_NODE_KEY_FILE": str(work / "gateway-node.key"),
            "GATEWAY_NODE_PUBKEY_FILE": str(work / "gateway_public_key_hex"),
            "GATEWAY_ATTACHMENT_DIR": str(work / "attachments"), "GATEWAY_WORKSPACE_DIR": str(work / "workspaces"),
            "GATEWAY_WORKSPACE_SYNC": "true", "GATEWAY_WORKSPACE_TOOLS": "true", "GATEWAY_EXEC": "all",
            "GATEWAY_SHELL_SESSIONS": "true"}))
        G = f"http://127.0.0.1:{gw_port}"
        if not wait_for("gateway health", lambda: call(G, "GET", "/health", timeout=2)[0] == 200 or gw.poll() is not None, 30) \
                or gw.poll() is not None:
            print("the gateway did not start; run with --keep and read gateway.log", file=sys.stderr)
            return 2
        pub_file = work / "gateway_public_key_hex"
        pub = wait_for("gateway public key", lambda: pub_file.exists() and pub_file.read_text().strip(), 10)
        if not pub:
            return 2

        # 5. Runner container. SECURITY: the socket folder belongs to the runner's user (as root) or to the caller,
        #    and the gateway key folder holds only the public key, mounted read-only.
        sock_dir, key_dir = work / "sock", work / "gwkey"
        sock_dir.mkdir(mode=0o770)
        key_dir.mkdir(mode=0o755)
        (key_dir / "gateway_public_key_hex").write_text(pub + "\n")
        (key_dir / "gateway_public_key_hex").chmod(0o644)
        uid, gid = (RUNNER_UID, RUNNER_GID) if os.geteuid() == 0 else (os.getuid(), os.getgid())
        if os.geteuid() == 0:
            os.chown(sock_dir, uid, gid)
        r = subprocess.run([
            ctr(), "run", "-d", "--name", name, "--network", "none", "--cap-drop", "ALL",
            "--security-opt", "no-new-privileges:true", "--read-only", "--user", f"{uid}:{gid}", "--pids-limit", "256",
            "--memory", "1g", "--memory-swap", "1g", "--cpus", "1", "--ulimit", "core=0",
            "--tmpfs", f"/work:rw,exec,nosuid,nodev,size=512m,{container_engine.tmpfs_owner(uid, gid)},mode=0700",
            "--tmpfs", f"/tmp:rw,nosuid,nodev,noexec,size=16m,{container_engine.tmpfs_owner(uid, gid)},mode=0700",
            "-e", f"P2P_SANDBOX_GATEWAY_ID={GATEWAY_ID}", "-e", "P2P_SANDBOX_GATEWAY_PUBKEY_FILE=/gateway/gateway_public_key_hex",
            "-v", f"{key_dir}:/gateway:ro", "-v", f"{sock_dir}:/run/p2p-sandbox", args.image], capture_output=True, text=True)
        if r.returncode != 0:
            print(r.stderr[-1000:], file=sys.stderr)
            return 2
        sock = sock_dir / "sandbox.sock"
        if not wait_for("runner socket", lambda: sock.exists(), 30):
            return 2

        # 6. Go node with the runner's socket and the workspace tool host (holds the project's copy).
        cfg = {"node_name": "shell-session-e2e", "gateway_url": f"http://127.0.0.1:{node_port}", "gateway_id": GATEWAY_ID,
               "gateway_public_key_hex": pub, "identity_key_file": str(work / "node.key"),
               "enroll_token_file": str(work / "enroll.token"), "ollama_url": ol, "heartbeat_interval_s": 1,
               "status_listen": f"127.0.0.1:{st_port}", "workspace_root": str(work / "node-workspaces"),
               "sandbox_socket": str(sock), "mcp_host": {"enabled": True, "node_path": node_js},
               "max_cpu_util_pct": 100, "max_ram_util_pct": 100, "hardware": {"cpu_cores": 4, "ram_gb": 16}}
        (work / "node.json").write_text(json.dumps(cfg))
        (work / "node.json").chmod(0o600)
        start("node", [str(node_bin), "--config", str(work / "node.json")], child_env(work, {}))

        # 7. A throw-away key and a project with one file, copied to the node.
        # 20 requests a second, as desktop_commander_stack_e2e.py: the default 5/s (burst 10) is too low for the
        # hostile-argument and polling steps of this test. Throw-away key on a loopback gateway, one run only.
        st, d, _ = call(G, "POST", "/v1/admin/keys", admin, {"name": "shell-session-e2e", "monthly_token_cap": 100000,
                                                            "rps": 20})
        key = d.get("key", "")
        if not c.check(st == 201 and bool(key), "a throw-away key"):
            return 1
        st, d, _ = call(G, "POST", "/v1/projects", key, {"name": "shell-session-e2e"})
        pid = d.get("id", "")
        boundary = "ss" + secrets.token_hex(8)
        body = (f"--{boundary}\r\nContent-Disposition: form-data; name=\"file\"; filename=\"hello.py\"\r\n"
                f"Content-Type: application/octet-stream\r\n\r\nprint('hello from the workspace')\n\r\n--{boundary}--\r\n").encode()
        st, d, _ = call(G, "POST", "/v1/files", key, raw=body, ctype="multipart/form-data; boundary=" + boundary)
        st, d, text = call(G, "POST", f"/v1/projects/{pid}/workspace/commit", key,
                           {"base_version": 0, "changes": [{"path": "hello.py", "file_id": d.get("id", "")}]})
        if not c.check(st == 200 and bool(pid), "a project with one committed file", text):
            return 1
        synced = wait_for("copy request", lambda: call(G, "POST", f"/v1/projects/{pid}/workspace/sync", key)[0] in (200, 202), 60, 2)
        ready = synced and wait_for("copy ready", lambda: call(G, "GET", f"/v1/projects/{pid}/workspace/sync", key)[1].get("state") == "ready", 90, 1)
        if not c.check(bool(ready), "the project is copied to the node"):
            return 1

        def tool(name_: str, a: dict):
            return call(G, "POST", f"/v1/projects/{pid}/workspace/tools/{name_}", key, {"arguments": a})

        def st_of(d_: dict) -> dict:
            return d_.get("structured") or {}

        def read_until(proc: str, needle: str, limit_s: float = 40.0) -> str:
            """Read a process's output with waits until needle shows up or limit_s passes; returns all output."""
            out, off, end = "", 0, time.monotonic() + limit_s
            while time.monotonic() < end:
                s_, d_, t_ = tool("process_read", {"proc_id": proc, "offset": off, "wait_ms": 3000})
                if s_ != 200:
                    return out + f"<read {s_}: {t_[:200]}>"
                out += st_of(d_).get("data", "")
                off = st_of(d_).get("next_offset", off)
                if needle in out or st_of(d_).get("eof"):
                    return out
            return out

        # 8. Listed and available on this node.
        st, d, text = call(G, "GET", f"/v1/projects/{pid}/workspace/tools", key)
        ss = [e for e in d.get("data", []) if e.get("toolkit") == "shell-session"]
        c.check(len(ss) == 6 and all(e.get("available") and e.get("allowed") for e in ss), "the six shell-session tools are listed and available", ss)

        # 9. Hostile arguments: refused by the gateway before anything is signed.
        bad = [("process_start", {"argv": ["python3", "-c", "print(1)\x00"]}), ("process_start", {"argv": []}),
               ("process_start", {"argv": ["ls"], "cwd": "../../etc"}), ("process_read", {"proc_id": "../p1"}),
               ("process_write", {"proc_id": "p1", "data": "x" * 5000})]
        codes = [tool(n, a)[0] for n, a in bad]
        c.check(all(s_ == 400 for s_ in codes), "hostile arguments are refused (NUL, empty argv, cwd outside, bad id, oversized data)", codes)

        # 10. A server and its client over the runner's loopback.
        st, d, text = tool("process_start", {"argv": ["python3", "-u", "-m", "http.server", "8000", "--bind", "127.0.0.1"]})
        p1 = st_of(d).get("proc", {})
        c.check(st == 200 and p1.get("proc_id") == "p1" and p1.get("state") == "running" and d.get("untrusted") is True,
                "process_start opens the session and starts a web server (result marked untrusted)", text)
        out = read_until("p1", "Serving HTTP")
        c.check("Serving HTTP" in out, "process_read shows the server's output", out)
        client = "import urllib.request as u; r = u.urlopen('http://127.0.0.1:8000/hello.py'); print(r.status, r.read().decode().strip())"
        st, d, text = tool("process_start", {"argv": ["python3", "-c", client]})
        out = read_until("p2", "hello from the workspace") if st == 200 else text
        c.check(st == 200 and "200 print('hello from the workspace')" in out,
                "a second process reaches the server over loopback and gets the project's file", out)

        # 11. No internet from a session process.
        net = ("import socket\ntry:\n    socket.create_connection(('1.1.1.1', 80), timeout=3)\n    print('CONNECTED')\n"
               "except OSError as e:\n    print('BLOCKED', type(e).__name__)\n")
        st, d, text = tool("process_start", {"argv": ["python3", "-c", net]})
        out = read_until("p3", "BLOCKED") if st == 200 else text
        c.check("BLOCKED" in out and "CONNECTED" not in out, "a session process cannot reach the internet", out)

        # 12. A REPL through process_write.
        st, d, text = tool("process_start", {"argv": ["python3", "-u", "-i", "-q"]})
        st2, d2, text2 = tool("process_write", {"proc_id": "p4", "data": "print(6 * 7)\n"})
        out = read_until("p4", "42") if st == 200 and st2 == 200 else text + text2
        c.check("42" in out and st_of(d2).get("written") == 13, "a REPL answers through process_write", out)

        # 13. The session holds the runner: other sandbox tools wait for session_close.
        st, d, text = tool("run_command", {"argv": ["true"]})
        c.check(st == 503 and "session_close" in text, "run_command is refused while the session holds the runner", (st, text[:200]))

        # 14. Stop, list, close.
        st, d, text = tool("process_stop", {"proc_id": "p1"})
        c.check(st == 200 and st_of(d).get("proc", {}).get("state") in ("stopped", "exited"), "process_stop ends the server", text)
        st, d, text = tool("process_list", {})
        procs_ = st_of(d).get("procs", [])
        c.check(st == 200 and [p.get("proc_id") for p in procs_] == ["p1", "p2", "p3", "p4"], "process_list shows the four processes", text)
        st, d, text = tool("session_close", {})
        c.check(st == 200 and st_of(d).get("closed") is True, "session_close ends the session", text)
        st, d, text = tool("process_list", {})
        c.check(st == 409 and d.get("error", {}).get("code") == "no_session", "after the close there is no session", (st, text[:200]))

        # 15. The runner is free again: a plain job runs.
        st, d, text = tool("run_command", {"argv": ["python3", "hello.py"]})
        c.check(st == 200 and "hello from the workspace" in text, "after the close the runner takes a run_command again", (st, text[:300]))
    finally:
        for p in procs:
            p.terminate()
        for p in procs:
            try:
                p.wait(timeout=10)
            except subprocess.TimeoutExpired:
                p.kill()
        for log in logs:
            log.close()
        r = subprocess.run([ctr(), "logs", "--tail", "20", name], capture_output=True, text=True)
        if r.returncode == 0:
            print("== runner log (last 20 lines)")
            for line in (r.stdout + r.stderr).splitlines():
                print("    " + line)
        if args.keep:
            print(f"kept: work folder {work}, container {name}")
        else:
            subprocess.run([ctr(), "rm", "-f", name], capture_output=True)
            shutil.rmtree(work, ignore_errors=True)
    print(f"\n{c.passed}/{c.passed + c.failed} checks passed")
    return 0 if c.failed == 0 else 1


if __name__ == "__main__":
    sys.exit(main())
