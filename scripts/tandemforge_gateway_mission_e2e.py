#!/usr/bin/env python3
"""Real-stack check of TandemForge missions on a gateway (ADR-028 client side C4c, --ui added in the C4 follow-up).

Purpose: TandemForge's gateway mission client (``tandemforge/p2pai_missions.py``) is unit-tested against a fake
gateway. This script runs it against the real parts of this checkout, the way the mission view does
(docs/commands/tandemforge-gateway-mission-e2e.md, docs/features/tandemforge-interop.md):

    TandemForge client  ->  gateway (native, loopback; projects, workspace sync, agent runs, GATEWAY_EXEC)
                                 <- Go node (native; the project copy and the workspace tool host)
                                      -> sandbox runner (Docker: no network, read-only, non-root)
                                      -> scripted test-only model (loopback)

The scripted model reads src/app.py, writes a fix, runs the project's unittest tests in the sandbox, then answers.

Checks: a TandemForge connection (trust mine) on the gateway; refused when the project is set to this computer
only, with nothing sent; the mission uploads only tracked files without secrets; the gateway copies it to the node
and runs it; TandemForge approves the write and run_tests and nothing else; the run's tests passed in the sandbox;
the change set holds the fix and the user's project is unchanged; the caps counted the mission; a follow-up mission
reuses the gateway project; clean-up deletes it after a day.

With --ui, TandemForge's own backend serves its built UI (apps/desktop/dist) with a per-launch API token, and
scripts/tandemforge_gateway_mission_ui.mjs clicks through the mission's gateway panel in Chromium: no gateway on
"this computer only"; then preview, left-out list, Load models, Run, the review text, and Stop (the run is
cancelled on the gateway too).

Inputs: the checkout; --tandemforge (path of a TandemForge checkout), --python (a Python with TandemForge's
dependencies, default this one), --image, --no-build, --keep, --ui, --shots DIR. No environment variable is read,
except that --ui passes NODE_PATH and PLAYWRIGHT_BROWSERS_PATH on to the browser script (where Playwright lives).
Outputs: PASS/FAIL lines, a summary line and exit 0 (all passed), 1 (a check failed) or 2 (setup error).
Trust boundaries: every listener is on 127.0.0.1 with an ephemeral port. The runner container has no network.

Security notes:
  - SECURITY: keys and tokens are generated per run with a CSPRNG (secrets), live in a 0700 mkdtemp folder and are
    never printed (CWE-532, CWE-798). The work folder and the container are removed unless --keep. Children get
    the gateway key and the TandemForge token through owner-only files, never argv (CWE-214).
  - SECURITY: subprocesses get argument lists, never a shell string (CWE-78); children get an environment built from
    scratch (CWE-526).
  - SECURITY: the runner uses the production hardening of deploy/peer-node/compose.yml (CIS Docker 5.x).
  - SECURITY: GATEWAY_EXEC=all applies to this throw-away loopback gateway only.
  - SECURITY: the scripted model is test-only, loopback-only, and has no file or shell access.
Dependencies: Python standard library; Go toolchain; Docker; Node.js 22.13+; the TandemForge checkout and its
Python dependencies (httpx, fastapi). Linux only.
"""
from __future__ import annotations

import argparse
import json
import os
import secrets
import shutil
import subprocess
import sys
import tempfile
import time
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
sys.path.insert(0, str(ROOT / "scripts"))
from shell_session_stack_e2e import Checks, call, child_env, free_port, wait_for  # noqa: E402

GATEWAY_ID = "tf-mission-e2e"
RUNNER_UID, RUNNER_GID = 10002, 10001
MODEL = "mock-model:1b"
FIXED = "def add(a, b):\n    return a + b\n"
SLOW_S = 120  # how long the scripted model waits while ui-slow.flag exists (longer than the Stop check needs)
UI_SCRIPT = ROOT / "scripts" / "tandemforge_gateway_mission_ui.mjs"


# ---------------------------------------------------------------------------
# The scripted model (run as a child: --mock-ollama PORT)
# ---------------------------------------------------------------------------

def mock_ollama(port: int) -> int:
    """A test-only Ollama stand-in whose /api/chat follows a fixed script when tools are offered.

    Step by the number of tool results already in the conversation: read_file, write_file, run_tests, answer.
    SECURITY: binds 127.0.0.1 only; reads nothing but the request; no file or shell access.
    """
    sys.path.insert(0, str(ROOT / "deploy"))
    sys.path.insert(0, str(ROOT / "P2P-AI-Nodes" / "Python"))
    from http.server import ThreadingHTTPServer

    import mock_ollama as mo

    class Scripted(mo.ComposeOllamaHandler):
        def do_POST(self):
            b = self.body()
            if self.path == "/api/chat" and b.get("tools"):
                # --ui's Stop check: while the flag file exists (cwd = the work folder), the model "thinks" for a
                # long time, so the step is still running when the browser presses Stop.
                if Path("ui-slow.flag").exists():
                    time.sleep(SLOW_S)
                done = sum(1 for m in b.get("messages") or [] if isinstance(m, dict) and m.get("role") == "tool")
                script = [("read_file", {"path": "src/app.py"}),
                          ("write_file", {"path": "src/app.py", "text": FIXED}),
                          ("run_tests", {"framework": "unittest"})]
                if done < len(script):
                    name, args = script[done]
                    return self.ndjson([{"message": {"role": "assistant", "content": "", "tool_calls": [
                        {"function": {"name": name, "arguments": args}}]}, "done": False},
                        {"done": True, "eval_count": 5}])
                last = next((m for m in reversed(b["messages"]) if m.get("role") == "tool"), {})
                verdict = "tests passed" if '"exit_code": 0' in str(last.get("content", "")) or '"exit_code":0' in str(last.get("content", "")) else "tests did not pass"
                return self.ndjson([{"message": {"role": "assistant", "content": f"Fixed add(); {verdict}."}, "done": False},
                                    {"done": True, "eval_count": 9}])
            return super().do_POST()

    srv = ThreadingHTTPServer(("127.0.0.1", port), Scripted)
    srv.daemon_threads = True
    srv.owner = mo.Mock([MODEL])
    srv.owner.hang = 0.0
    srv.serve_forever()
    return 0


# ---------------------------------------------------------------------------
# The TandemForge side (run as a child: --client WORK GATEWAY_URL KEY_FILE)
# ---------------------------------------------------------------------------

def client(work: Path, gateway: str, key: str) -> int:
    """Run TandemForge's mission client against the gateway; prints PASS/FAIL lines and a JSON summary."""
    import asyncio
    import time

    from tandemforge import p2pai_connections as pc
    from tandemforge import p2pai_missions as pm

    c = Checks()
    pm.POLL_SECONDS = 0.5
    root = work / "tf-project"
    make_project(root)
    secret = (root / ".env").read_text()

    conn = pc.add("local", "E2E gateway", gateway, "mine")
    pc.set_key(conn["id"], key)
    pc.update(conn["id"], consent=True)
    cid = conn["id"]

    try:
        asyncio.run(pm.run_mission(str(root), cid, MODEL, "Fix add()", "local"))
        c.check(False, "refused when the project is set to this computer only")
    except pm.MissionError as exc:
        c.check("this computer only" in str(exc), "refused when the project is set to this computer only", exc)

    events: list[dict] = []
    try:
        r = asyncio.run(pm.run_mission(str(root), cid, MODEL, "Fix add() so test_app passes.", "mine",
                                       on_event=events.append))
    except pm.MissionError as exc:
        c.check(False, "the mission runs on the gateway", exc)
        print(json.dumps({"passed": c.passed, "failed": c.failed}))
        return 1
    kinds = [e["kind"] for e in events]
    c.check(kinds[:5] == ["project", "uploaded", "copied", "tools", "run"] and kinds[-1] == "collected",
            "project, upload, copy to the node, tool list, run and collection happen in order", kinds)
    tools = next(e for e in events if e["kind"] == "tools")["tools"]
    c.check("run_tests" in tools and "write_file" in tools and "run_command" not in tools,
            "the run asked for the file tools and run_tests the gateway offers, never run_command", tools)
    uploaded = next(e for e in events if e["kind"] == "uploaded")
    c.check(uploaded["files"] == 3, "only the three tracked files without secrets were sent (not .env)", uploaded)
    c.check(r.approved == 2 and r.rejected == 0, "TandemForge approved the write and run_tests", (r.approved, r.rejected))
    c.check("tests passed" in r.summary, "the project's tests passed in the node's sandbox after the fix", r.summary)
    by_path = {x["path"]: x for x in r.changes}
    c.check(set(by_path) == {"src/app.py"} and by_path["src/app.py"]["content"] == FIXED.encode()
            and by_path["src/app.py"]["action"] == "modify", "the change set holds the fix", list(by_path))
    c.check((root / "src" / "app.py").read_text() == "def add(a, b):\n    return a - b\n",
            "the user's project is unchanged (review first)")
    u = pc.usage(cid)
    c.check(u["calls_total"] == 1 and u["tokens_total"] > 0, "the mission counted against the connection's caps", u)

    events2: list[dict] = []
    r2 = asyncio.run(pm.run_mission(str(root), cid, MODEL, "Fix add() so test_app passes.", "mine",
                                    on_event=events2.append))
    first = next(e for e in events2 if e["kind"] == "project")
    c.check(first.get("reused") is True and r2.project_id == r.project_id,
            "a follow-up mission reuses the gateway project", first)
    report = asyncio.run(pm.cleanup_expired(now=time.time() + pm.KEEP_SECONDS + 1))
    c.check(report["deleted"] == [r.project_id], "clean-up deletes the gateway project after a day", report)
    with open(work / "client-done.json", "w") as fh:
        json.dump({"project_id": r.project_id, "secret_sent": False}, fh)
    assert secret  # read before the mission, compared by the parent after it
    print(json.dumps({"passed": c.passed, "failed": c.failed}))
    return 0 if c.failed == 0 else 1


# ---------------------------------------------------------------------------
# --ui: TandemForge's own backend and built UI, driven in Chromium
# ---------------------------------------------------------------------------

def make_project(root: Path) -> None:
    """The throw-away git project both parts use: a bug in src/app.py, a unittest test, a .env with a random value."""
    (root / "src").mkdir(parents=True)
    (root / "src" / "app.py").write_text("def add(a, b):\n    return a - b\n")
    (root / "test_app.py").write_text(
        "import unittest\nfrom src.app import add\n\n\nclass T(unittest.TestCase):\n"
        "    def test_add(self):\n        self.assertEqual(add(2, 3), 5)\n")
    (root / "src" / "__init__.py").write_text("# package\n")
    (root / ".env").write_text("TOKEN=" + secrets.token_hex(8) + "\n")
    git = ["git", "-C", str(root), "-c", "user.email=e2e@example.org", "-c", "user.name=e2e"]
    subprocess.run(git + ["init", "-q"], check=True)
    subprocess.run(git + ["add", "."], check=True)
    subprocess.run(git + ["commit", "-qm", "start"], check=True)


def ui_part(c, args, work: Path, tf_src: Path, tf_dist: Path, gateway: str, key: str, ol: str, start, node_js: str) -> None:
    """Start TandemForge's backend with its built UI on loopback and run the Playwright click-through.

    SECURITY: a per-launch API token (CSPRNG) is required on every /api call, as in the desktop app; the token
    and the gateway key reach the browser script through owner-only files, never argv (CWE-214); the backend
    gets an environment built from scratch (CWE-526) and its own database and connections folder in the work
    folder, so the user's TandemForge data is never touched.
    """
    ui = work / "tf-ui"
    ui.mkdir(mode=0o700)
    root = ui / "project"
    make_project(root)
    token = secrets.token_hex(24)
    for name, value in (("token", token), ("key", key)):
        (ui / name).write_text(value)
        (ui / name).chmod(0o600)
    port = free_port()
    tf = f"http://127.0.0.1:{port}"
    srv = start("tandemforge", [args.python, str(tf_src.parent / "server.py")], child_env(work, {
        "PYTHONPATH": str(tf_src) + os.pathsep + str(tf_src.parent), "TANDEMFORGE_HOST": "127.0.0.1",
        "TANDEMFORGE_PORT": str(port), "TANDEMFORGE_DB": str(ui / "db" / "tandemforge.sqlite"),
        "TANDEMFORGE_SEED_DEMO": "0", "TANDEMFORGE_FRONTEND_DIST": str(tf_dist), "TANDEMFORGE_API_TOKEN": token,
        "TANDEMFORGE_P2PAI_CONNECTIONS_DIR": str(ui / "conns"), "OLLAMA_BASE_URL": ol}))
    if not c.check(bool(wait_for("TandemForge backend", lambda: call(tf, "GET", "/api/health", timeout=2)[0] == 200
                                 or srv.poll() is not None, 60)) and srv.poll() is None,
                   "TandemForge's backend started with its built UI"):
        return
    cfg = {"tf": tf, "token_file": str(ui / "token"), "gateway": gateway, "key_file": str(ui / "key"),
           "root": str(root), "model": MODEL, "slow_flag": str(work / "ui-slow.flag"),
           "shots": str(Path(args.shots).resolve()) if args.shots else ""}
    if args.shots:
        Path(args.shots).mkdir(parents=True, exist_ok=True)
    (ui / "ui.json").write_text(json.dumps(cfg))
    (ui / "ui.json").chmod(0o600)
    # Only where Playwright and its browser live are passed on (no secrets in either variable).
    pw_env = {k: os.environ[k] for k in ("NODE_PATH", "PLAYWRIGHT_BROWSERS_PATH") if os.environ.get(k)}
    out = subprocess.run([node_js, str(UI_SCRIPT), str(ui / "ui.json")], cwd=ui, env=child_env(work, pw_env),
                         capture_output=True, text=True, timeout=900)
    print(out.stdout, end="", flush=True)
    if out.returncode != 0 and out.stderr.strip():
        print(out.stderr[-2000:], file=sys.stderr)
    try:
        sub = json.loads(out.stdout.strip().splitlines()[-1])
    except (ValueError, IndexError):
        sub = {"passed": 0, "failed": 1}
    c.passed += int(sub.get("passed", 0))
    c.failed += max(int(sub.get("failed", 1)), 1 if out.returncode != 0 else 0)
    (work / "ui-slow.flag").unlink(missing_ok=True)


# ---------------------------------------------------------------------------
# The stack
# ---------------------------------------------------------------------------

def main() -> int:
    if len(sys.argv) >= 3 and sys.argv[1] == "--mock-ollama":
        return mock_ollama(int(sys.argv[2]))
    if len(sys.argv) >= 5 and sys.argv[1] == "--client":
        # SECURITY: the key comes from an owner-only file named on the command line, never argv itself (CWE-214).
        return client(Path(sys.argv[2]), sys.argv[3], Path(sys.argv[4]).read_text().strip())
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--tandemforge", required=True, help="path of a TandemForge checkout")
    ap.add_argument("--python", default=sys.executable, help="a Python with TandemForge's dependencies")
    ap.add_argument("--image", default="p2p-ai/sandbox:dev", help="runner image (default p2p-ai/sandbox:dev)")
    ap.add_argument("--no-build", action="store_true", help="use the image as it is (default: build it first)")
    ap.add_argument("--keep", action="store_true", help="keep the work folder and the runner container")
    ap.add_argument("--ui", action="store_true",
                    help="also click through TandemForge's gateway panel in Chromium (needs apps/desktop/dist and Playwright)")
    ap.add_argument("--shots", metavar="DIR", help="with --ui: save the screenshots in this folder")
    args = ap.parse_args()
    tf_src = Path(args.tandemforge).resolve() / "packages" / "python" / "src"
    if not (tf_src / "tandemforge" / "p2pai_missions.py").is_file():
        print("--tandemforge must be a TandemForge checkout with p2pai_missions.py", file=sys.stderr)
        return 2
    for tool in ("go", ctr(), "git"):
        if shutil.which(tool) is None:
            print(f"{tool} is required", file=sys.stderr)
            return 2
    node_js = shutil.which("node")
    if node_js is None:
        print("Node.js 22.13+ is required", file=sys.stderr)
        return 2
    tf_dist = Path(args.tandemforge).resolve() / "apps" / "desktop" / "dist"
    if args.ui and not (tf_dist / "index.html").is_file():
        print("--ui needs TandemForge's built UI: run `npx vite build` in apps/desktop first", file=sys.stderr)
        return 2

    work = Path(tempfile.mkdtemp(prefix="tf-mission-e2e-"))  # SECURITY: 0700, unique (CWE-377)
    name = f"p2p-tf-mission-e2e-{os.getpid()}"
    procs, logs = [], []
    c = Checks()
    try:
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

        start("mock-ollama", [sys.executable, str(Path(__file__).resolve()), "--mock-ollama", str(ol_port)],
              child_env(work, {}))
        ol = f"http://127.0.0.1:{ol_port}"
        if not wait_for("scripted model", lambda: call(ol, "GET", "/api/version", timeout=2)[0] == 200, 20):
            return 2

        gw = start("gateway", [str(gw_bin)], child_env(work, {
            "GATEWAY_LISTEN": f"127.0.0.1:{gw_port}", "GATEWAY_ID": GATEWAY_ID, "GATEWAY_ADMIN_KEY": admin,
            "GATEWAY_ENROLL_TOKEN": enroll, "GATEWAY_SIGNING_KEY": signing,
            "GATEWAY_NODE_LISTEN": f"127.0.0.1:{node_port}", "GATEWAY_NODE_KEY_FILE": str(work / "gateway-node.key"),
            "GATEWAY_NODE_PUBKEY_FILE": str(work / "gateway_public_key_hex"),
            "GATEWAY_ATTACHMENT_DIR": str(work / "attachments"), "GATEWAY_WORKSPACE_DIR": str(work / "workspaces"),
            "GATEWAY_WORKSPACE_SYNC": "true", "GATEWAY_WORKSPACE_TOOLS": "true", "GATEWAY_EXEC": "all",
            "GATEWAY_AGENT_RUNS": "true"}))
        G = f"http://127.0.0.1:{gw_port}"
        if not wait_for("gateway health", lambda: call(G, "GET", "/health", timeout=2)[0] == 200 or gw.poll() is not None, 30) \
                or gw.poll() is not None:
            print("the gateway did not start; run with --keep and read gateway.log", file=sys.stderr)
            return 2
        pub_file = work / "gateway_public_key_hex"
        pub = wait_for("gateway public key", lambda: pub_file.exists() and pub_file.read_text().strip(), 10)
        if not pub:
            return 2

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

        cfg = {"node_name": "tf-mission-e2e", "gateway_url": f"http://127.0.0.1:{node_port}", "gateway_id": GATEWAY_ID,
               "gateway_public_key_hex": pub, "identity_key_file": str(work / "node.key"),
               "enroll_token_file": str(work / "enroll.token"), "ollama_url": ol, "heartbeat_interval_s": 1,
               "status_listen": f"127.0.0.1:{st_port}", "workspace_root": str(work / "node-workspaces"),
               "sandbox_socket": str(sock), "mcp_host": {"enabled": True, "node_path": node_js},
               "max_cpu_util_pct": 100, "max_ram_util_pct": 100, "hardware": {"cpu_cores": 4, "ram_gb": 16},
               "allowed_models": [MODEL]}
        (work / "node.json").write_text(json.dumps(cfg))
        (work / "node.json").chmod(0o600)
        start("node", [str(node_bin), "--config", str(work / "node.json")], child_env(work, {}))

        st, d, _ = call(G, "POST", "/v1/admin/keys", admin, {"name": "tf-mission-e2e", "monthly_token_cap": 100000})
        key = d.get("key", "")
        if not c.check(st == 201 and bool(key), "a throw-away key on the gateway"):
            return 1
        ready = wait_for("the node serves the model",
                         lambda: any(m.get("id") == MODEL for m in call(G, "GET", "/v1/models", key)[1].get("data", [])), 60, 1)
        if not c.check(bool(ready), "the node attached and serves the model", call(G, "GET", "/v1/models", key)[2]):
            return 1

        # The TandemForge side runs in its own Python with TandemForge on the path and its own folders.
        tf_env = child_env(work, {"PYTHONPATH": str(tf_src), "TANDEMFORGE_P2PAI_CONNECTIONS_DIR": str(work / "tf-conns")})
        (work / "client.key").write_text(key)
        (work / "client.key").chmod(0o600)
        out = subprocess.run([args.python, str(Path(__file__).resolve()), "--client", str(work), G, str(work / "client.key")],
                             cwd=work, env=tf_env, capture_output=True, text=True, timeout=900)
        print(out.stdout, end="", flush=True)
        if out.returncode != 0 and out.stderr.strip():
            # The client's own traceback, if it crashed; it holds no key (keys never reach an exception text).
            print(out.stderr[-3000:], file=sys.stderr)
        tail = out.stdout.strip().splitlines()[-1] if out.stdout.strip() else "{}"
        try:
            sub = json.loads(tail)
        except ValueError:
            sub = {"passed": 0, "failed": 1}
        c.passed += int(sub.get("passed", 0))
        c.failed += max(int(sub.get("failed", 1)), 1 if out.returncode != 0 else 0)
        # The secret in the project's .env never reached the gateway's stored files.
        secret = (work / "tf-project" / ".env").read_text().strip().split("=", 1)[1]
        leaked = False
        for path in (work / "attachments").rglob("*"):
            if path.is_file() and secret.encode() in path.read_bytes():
                leaked = True
        c.check(not leaked, "the project's .env value is not in any file the gateway stored")
        if args.ui:
            ui_part(c, args, work, tf_src, tf_dist, G, key, ol, start, node_js)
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
        if not args.keep:
            subprocess.run([ctr(), "rm", "-f", name], capture_output=True)
            shutil.rmtree(work, ignore_errors=True)
        else:
            print(f"kept: {work} and container {name}", flush=True)
    print(f"SUMMARY: {c.passed} passed, {c.failed} failed", flush=True)
    return 0 if c.failed == 0 else 1


if __name__ == "__main__":
    sys.exit(main())
