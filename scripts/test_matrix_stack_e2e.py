#!/usr/bin/env python3
"""Real-stack check of test_matrix: one Go gateway, one Go node and runner per Linux image, the tool called like a client.

Purpose: test_matrix (P2P-AI-Gateways/Go/internal/gateway/test_matrix_tool.go) is unit-tested against fake nodes.
This script runs the real parts together, one node + sandbox runner pair per image given (each image a different Linux
distribution), and calls the tool the way a client does (docs/commands/test-matrix-stack-e2e.md,
docs/features/test-matrix.md):

    gateway (native, loopback) <- node 1..N (native, Go) -> runner 1..N (Docker: no network, read-only, non-root)

Checks: every runner attaches and the project is copied to one node; test_matrix answers one entry per distribution,
each tested on the project's version with the same pytest step; a test that fails on one distribution only (--fail-on)
fails there and passes elsewhere, and the call says so per environment, without a merged verdict; no peer id is in the
answer; after a write_file the copy differs from the version, so only the copy's environment is tested and the others
are listed with the reason; hostile arguments are refused before anything is sent.

Inputs: the checkout; --image (repeat, at least two distinct distributions), --fail-on, --keep (see the docs page). No
environment variable is read.
Outputs: PASS/FAIL lines, a summary line and exit 0 (all passed), 1 (a check failed) or 2 (setup error).
Trust boundaries: the gateway, the nodes and the mock Ollama listen on 127.0.0.1 with ephemeral ports. The runner
containers have no network; only their Unix socket folder and the gateway's public key (read-only) are mounted.

Security notes:
  - SECURITY: keys and tokens are generated per run with a CSPRNG (secrets), live in a 0700 mkdtemp folder and are
    never printed (CWE-532, CWE-798). The work folder and the containers are removed unless --keep.
  - SECURITY: subprocesses get argument lists, never a shell string (CWE-78); every child gets an environment built
    from scratch, PATH and HOME only (CWE-526). Image names and --fail-on are allow-listed (CWE-20).
  - SECURITY: the runners start with the production hardening of deploy/peer-node/compose.yml: --network none,
    --read-only, --cap-drop ALL, no-new-privileges, non-root user, limits, tmpfs workspace (CIS Docker 5.x).
  - SECURITY: GATEWAY_EXEC=all applies to this throw-away loopback gateway only, whose keys exist for one run.
Dependencies: Python standard library; Go toolchain (builds the gateway and the node from this checkout); Docker (runs
the runner images, built beforehand: the release images p2p-ai/sandbox:dev-core-<os> or any image with
/usr/local/bin/p2psandbox, python3 and pytest); Node.js 22.13+ for the nodes' workspace tool host; the repo's
test-only mock Ollama (deploy/mock_ollama.py). Linux only (Unix sockets shared with containers).
"""
from __future__ import annotations

import argparse
import json
import os
import re
import secrets
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from shell_session_stack_e2e import Checks, call, child_env, free_port, wait_for  # noqa: E402  (same folder)

# Container engine: docker or podman, from P2P_CONTAINER_ENGINE (docs/features/container-engines.md).
# SECURITY: container_engine.choose() returns one of two fixed command names, never text from the environment
# (CWE-78, CWE-88).
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import container_engine  # noqa: E402


def ctr() -> str:
    """The container engine command to run ("docker" or "podman"); Docker when neither is installed."""
    return container_engine.choose(fallback="docker")


ROOT = Path(__file__).resolve().parents[1]
GATEWAY_ID = "test-matrix-e2e"
RUNNER_UID, RUNNER_GID = 10002, 10001  # the runner's user in deploy/peer-node/compose.yml
DEFAULT_IMAGES = ["p2p-ai/sandbox:dev-core-debian12", "p2p-ai/sandbox:dev-core-ubi9", "p2p-ai/sandbox:dev-core-ubuntu2604"]
# SECURITY: allow-lists for the two values that reach a command line or a file (CWE-20, CWE-78).
IMAGE_RE = re.compile(r"^[a-z0-9][a-z0-9._/-]{0,127}(:[A-Za-z0-9._-]{1,128})?(@sha256:[0-9a-f]{64})?$")
DISTRO_RE = re.compile(r"^(none|[a-z][a-z0-9]{0,31})$")

CALC = "def add(a, b):\n    return a + b\n"
TEST_CALC = "from calc import add\n\n\ndef test_add():\n    assert add(2, 3) == 5\n\n\ndef test_add_negative():\n    assert add(-1, 1) == 0\n"
# One test that reads the distribution from /etc/os-release and fails on FAIL_ON only: the per-environment answer
# must show that one failure without hiding the passes elsewhere.
TEST_ENV = ("from pathlib import Path\n\nFAIL_ON = {fail_on!r}\n\n\n"
            "def os_id():\n    for line in Path('/etc/os-release').read_text().splitlines():\n"
            "        if line.startswith('ID='):\n            return line[3:].strip('\"')\n    return ''\n\n\n"
            "def test_not_the_failing_distribution():\n    assert os_id() != FAIL_ON\n")


def upload(G: str, key: str, name: str, content: str) -> str:
    """Upload one file as multipart/form-data and return its id ("" on failure)."""
    boundary = "tm" + secrets.token_hex(8)
    body = (f"--{boundary}\r\nContent-Disposition: form-data; name=\"file\"; filename=\"{name}\"\r\n"
            f"Content-Type: application/octet-stream\r\n\r\n{content}\r\n--{boundary}--\r\n").encode()
    st, d, _ = call(G, "POST", "/v1/files", key, raw=body, ctype="multipart/form-data; boundary=" + boundary)
    return d.get("id", "") if st in (200, 201) else ""


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--image", action="append", default=None,
                    help="runner image, repeat once per distribution (default: the three dev-core release images)")
    ap.add_argument("--fail-on", default="ubuntu", help="os-release ID on which one test fails (default ubuntu; none)")
    ap.add_argument("--keep", action="store_true", help="keep the work folder and the runner containers")
    args = ap.parse_args()
    images = args.image or DEFAULT_IMAGES
    if len(images) < 2 or len(set(images)) != len(images) or not all(IMAGE_RE.match(i) for i in images):
        print("give at least two different --image values (lower-case image references)", file=sys.stderr)
        return 2
    if not DISTRO_RE.match(args.fail_on):
        print("--fail-on must be an os-release ID (lower-case letters and digits) or none", file=sys.stderr)
        return 2
    if sys.platform != "linux":
        print("Linux only: the nodes share Unix sockets with the runner containers", file=sys.stderr)
        return 2
    for tool in ("go", ctr()):
        if shutil.which(tool) is None:
            print(f"{tool} is required", file=sys.stderr)
            return 2
    node_js = shutil.which("node")
    if node_js is None:
        print("Node.js 22.13+ is required (the nodes' workspace tool host)", file=sys.stderr)
        return 2
    for image in images:
        if subprocess.run([ctr(), "image", "inspect", image], capture_output=True).returncode != 0:
            print(f"runner image {image} is not on this host; build it first (docs/commands/test-matrix-stack-e2e.md)",
                  file=sys.stderr)
            return 2

    work = Path(tempfile.mkdtemp(prefix="test-matrix-e2e-"))  # SECURITY: 0700, unique (CWE-377)
    names = [f"p2p-test-matrix-e2e-{os.getpid()}-{i}" for i in range(len(images))]
    procs, logs = [], []
    c = Checks()
    try:
        # 1. Build the gateway and the node from this checkout.
        gw_bin, node_bin = work / "gateway", work / "p2pnode"
        for out, cwd, pkg in ((gw_bin, ROOT / "P2P-AI-Gateways" / "Go", "./cmd/gateway"),
                              (node_bin, ROOT / "P2P-AI-Nodes" / "Go", "./cmd/p2pnode")):
            r = subprocess.run(["go", "build", "-o", str(out), pkg], cwd=cwd, capture_output=True, text=True)
            if r.returncode != 0:
                print(r.stderr[-2000:], file=sys.stderr)
                return 2

        # 2. Per-run secrets (never printed) and ports.
        admin, enroll, signing = (secrets.token_hex(24) for _ in range(3))
        gw_port, node_port, ol_port = free_port(), free_port(), free_port()
        (work / "enroll.token").write_text(enroll)
        (work / "enroll.token").chmod(0o600)

        def start(label: str, argv: list[str], env: dict) -> subprocess.Popen:
            log = open(work / f"{label}.log", "wb")
            logs.append(log)
            p = subprocess.Popen(argv, cwd=work, env=env, stdin=subprocess.DEVNULL, stdout=log, stderr=subprocess.STDOUT)
            procs.append(p)
            return p

        # 3. Test-only mock Ollama on loopback (a node needs a model backend to attach).
        start("mock-ollama", [sys.executable, str(ROOT / "deploy" / "mock_ollama.py")],
              child_env(work, {"PYTHONPATH": str(ROOT / "P2P-AI-Nodes" / "Python"), "MOCK_OLLAMA_MODELS": "mock-model:1b",
                               "MOCK_OLLAMA_PORT": str(ol_port), "MOCK_OLLAMA_HOST": "127.0.0.1"}))
        ol = f"http://127.0.0.1:{ol_port}"
        if not wait_for("mock Ollama", lambda: call(ol, "GET", "/api/version", timeout=2)[0] == 200, 20):
            return 2

        # 4. Gateway with project copies, sandbox tools and code jobs on (probing stays on, its default).
        gw = start("gateway", [str(gw_bin)], child_env(work, {
            "GATEWAY_LISTEN": f"127.0.0.1:{gw_port}", "GATEWAY_ID": GATEWAY_ID, "GATEWAY_ADMIN_KEY": admin,
            "GATEWAY_ENROLL_TOKEN": enroll, "GATEWAY_SIGNING_KEY": signing,
            "GATEWAY_NODE_LISTEN": f"127.0.0.1:{node_port}", "GATEWAY_NODE_KEY_FILE": str(work / "gateway-node.key"),
            "GATEWAY_NODE_PUBKEY_FILE": str(work / "gateway_public_key_hex"),
            "GATEWAY_ATTACHMENT_DIR": str(work / "attachments"), "GATEWAY_WORKSPACE_DIR": str(work / "workspaces"),
            "GATEWAY_WORKSPACE_SYNC": "true", "GATEWAY_WORKSPACE_TOOLS": "true", "GATEWAY_EXEC": "all"}))
        G = f"http://127.0.0.1:{gw_port}"
        if not wait_for("gateway health", lambda: call(G, "GET", "/health", timeout=2)[0] == 200 or gw.poll() is not None, 30) \
                or gw.poll() is not None:
            print("the gateway did not start; run with --keep and read gateway.log", file=sys.stderr)
            return 2
        pub_file = work / "gateway_public_key_hex"
        pub = wait_for("gateway public key", lambda: pub_file.exists() and pub_file.read_text().strip(), 10)
        if not pub:
            return 2
        key_dir = work / "gwkey"
        key_dir.mkdir(mode=0o755)
        (key_dir / "gateway_public_key_hex").write_text(pub + "\n")
        (key_dir / "gateway_public_key_hex").chmod(0o644)
        uid, gid = (RUNNER_UID, RUNNER_GID) if os.geteuid() == 0 else (os.getuid(), os.getgid())

        # 5. One runner container and one Go node per image.
        for i, image in enumerate(images):
            sock_dir = work / f"sock{i}"
            sock_dir.mkdir(mode=0o770)
            if os.geteuid() == 0:
                os.chown(sock_dir, uid, gid)
            r = subprocess.run([
                ctr(), "run", "-d", "--name", names[i], "--network", "none", "--cap-drop", "ALL",
                "--security-opt", "no-new-privileges:true", "--read-only", "--user", f"{uid}:{gid}", "--pids-limit", "256",
                "--memory", "1g", "--memory-swap", "1g", "--cpus", "1", "--ulimit", "core=0",
                "--tmpfs", f"/work:rw,exec,nosuid,nodev,size=512m,{container_engine.tmpfs_owner(uid, gid)},mode=0700",
                "--tmpfs", f"/tmp:rw,nosuid,nodev,noexec,size=16m,{container_engine.tmpfs_owner(uid, gid)},mode=0700",
                "-e", f"P2P_SANDBOX_GATEWAY_ID={GATEWAY_ID}", "-e", "P2P_SANDBOX_GATEWAY_PUBKEY_FILE=/gateway/gateway_public_key_hex",
                "-v", f"{key_dir}:/gateway:ro", "-v", f"{sock_dir}:/run/p2p-sandbox", image], capture_output=True, text=True)
            if r.returncode != 0:
                print(r.stderr[-1000:], file=sys.stderr)
                return 2
            sock = sock_dir / "sandbox.sock"
            if not wait_for(f"runner {i} socket", lambda: sock.exists(), 30):
                return 2
            cfg = {"node_name": f"test-matrix-e2e-{i}", "gateway_url": f"http://127.0.0.1:{node_port}",
                   "gateway_id": GATEWAY_ID, "gateway_public_key_hex": pub, "identity_key_file": str(work / f"node{i}.key"),
                   "enroll_token_file": str(work / "enroll.token"), "ollama_url": ol, "heartbeat_interval_s": 1,
                   "status_listen": f"127.0.0.1:{free_port()}", "workspace_root": str(work / f"node{i}-workspaces"),
                   "sandbox_socket": str(sock), "mcp_host": {"enabled": True, "node_path": node_js},
                   "max_cpu_util_pct": 100, "max_ram_util_pct": 100, "hardware": {"cpu_cores": 4, "ram_gb": 16}}
            (work / f"node{i}.json").write_text(json.dumps(cfg))
            (work / f"node{i}.json").chmod(0o600)
            start(f"node{i}", [str(node_bin), "--config", str(work / f"node{i}.json")], child_env(work, {}))

        def attached() -> int:
            st, d, _ = call(G, "GET", "/v1/admin/nodes/attached", admin, timeout=5)
            nodes = d.get("data", d.get("nodes", [])) if isinstance(d, dict) else []
            return len(nodes) if st == 200 and isinstance(nodes, list) else 0
        if not c.check(bool(wait_for("nodes attached", lambda: attached() >= len(images), 60, 1)),
                       f"all {len(images)} node + runner pairs attach", attached()):
            return 1

        # 6. A throw-away key and a small pytest project, copied to one of the nodes.
        st, d, _ = call(G, "POST", "/v1/admin/keys", admin, {"name": "test-matrix-e2e", "monthly_token_cap": 100000})
        key = d.get("key", "")
        if not c.check(st == 201 and bool(key), "a throw-away key"):
            return 1
        st, d, _ = call(G, "POST", "/v1/projects", key, {"name": "test-matrix-e2e"})
        pid = d.get("id", "")
        files = {"calc.py": CALC, "test_calc.py": TEST_CALC,
                 "test_env.py": TEST_ENV.format(fail_on="" if args.fail_on == "none" else args.fail_on)}
        changes = [{"path": p, "file_id": upload(G, key, p, body)} for p, body in files.items()]
        st, d, text = call(G, "POST", f"/v1/projects/{pid}/workspace/commit", key, {"base_version": 0, "changes": changes})
        if not c.check(st == 200 and bool(pid) and all(ch["file_id"] for ch in changes), "a project with three committed files", text):
            return 1
        synced = wait_for("copy request", lambda: call(G, "POST", f"/v1/projects/{pid}/workspace/sync", key)[0] in (200, 202), 60, 2)
        ready = synced and wait_for("copy ready", lambda: call(G, "GET", f"/v1/projects/{pid}/workspace/sync", key)[1].get("state") == "ready", 90, 1)
        if not c.check(bool(ready), "the project is copied to a node"):
            return 1

        def tool(name_: str, a: dict, timeout_ms: int = 120000):
            return call(G, "POST", f"/v1/projects/{pid}/workspace/tools/{name_}", key, {"arguments": a, "timeout_ms": timeout_ms},
                        timeout=400)

        # 7. Hostile arguments are refused before anything runs.
        st, _, text = tool("test_matrix", {"framework": "pytest", "argv": ["sh", "-c", "id"]})
        c.check(st == 400, "an unknown argument is refused", (st, text[:200]))
        st, _, text = tool("test_matrix", {"framework": "bash"})
        c.check(st == 400, "a framework outside the table is refused", (st, text[:200]))
        st, _, text = tool("test_matrix", {"framework": "pytest", "cwd": "../.."})
        c.check(st == 400, "a cwd outside the workspace is refused", (st, text[:200]))

        # 8. The matrix. The runners' probes may still be running right after attach: until every runner is
        #    confirmed, test_matrix lists fewer environments, so ask again for up to two minutes.
        def matrix():
            st_, d_, text_ = tool("test_matrix", {"framework": "pytest"})
            s_ = d_.get("structured", {}) if st_ == 200 else {}
            return (st_, d_, text_) if len(s_.get("tested_on", [])) >= len(images) else None
        got = wait_for("every environment in the matrix", matrix, 120, 5)
        st, d, text = got if got else tool("test_matrix", {"framework": "pytest"})
        s = d.get("structured", {})
        envs = s.get("environments", [])
        print("  environments: " + "; ".join(f"{e.get('environment')} [{e.get('tree')}] {e.get('status', e.get('reason'))}"
                                             for e in envs), flush=True)
        c.check(st == 200 and len(envs) == len(images) and all(e.get("tested") is True for e in envs),
                f"test_matrix tests all {len(images)} environments", (st, text[:400]))
        distros = [str(e.get("environment", "")).split(" ")[1] if len(str(e.get("environment", "")).split(" ")) > 1 else ""
                   for e in envs]
        c.check(len(set(distros)) == len(distros) and "" not in distros, "one entry per distribution, named", distros)
        trees = [e.get("tree") for e in envs]
        c.check(trees[:1] == ["copy"] and all(t == "version 1" for t in trees[1:]),
                "the copy's entry first, the others on version 1", trees)
        for e in envs:
            distro = str(e.get("environment", "")).split(" ")[1] if " " in str(e.get("environment", "")) else ""
            tests = e.get("tests") or {}
            if distro == args.fail_on:
                c.check(e.get("status") == "failed" and tests.get("failed") == 1 and tests.get("passed") == 2,
                        f"{distro}: the distribution test fails there, the two others pass", e)
            else:
                c.check(e.get("status") == "succeeded" and tests.get("passed") == 3,
                        f"{distro}: all three tests pass", e)
        want_err = args.fail_on in distros
        c.check(d.get("is_error") is want_err and d.get("untrusted") is True and d.get("verification") == "self_reported",
                "is_error follows the per-environment results; untrusted, self_reported", d.get("is_error"))
        c.check("do not merge them into one verdict" in s.get("note", ""), "the note asks for per-environment reporting", s.get("note"))
        st2, nodes, _ = call(G, "GET", "/v1/admin/nodes/attached", admin)
        peer_ids = [n.get("peer_id", "") for n in nodes.get("data", nodes.get("nodes", []))] if st2 == 200 else []
        c.check(bool(peer_ids) and not any(p and p in text for p in peer_ids), "no peer id in the answer")

        # 9. A change in the copy: only the copy's environment can test it; the others say why.
        st, d, text = tool("write_file", {"path": "calc.py", "text": CALC + "\n# changed in the copy\n"})
        c.check(st == 200 and d.get("is_error") is False, "write_file changes the copy", (st, text[:200]))
        st, d, text = tool("test_matrix", {"framework": "pytest"})
        s = d.get("structured", {})
        envs = s.get("environments", [])
        c.check(st == 200 and len(s.get("tested_on", [])) == 1 and envs[:1] and envs[0].get("tree") == "copy",
                "after the change only the copy's environment is tested", (st, text[:300]))
        c.check(all(e.get("tested") is False and e.get("reason") == "copy_has_changes" for e in envs[1:]) and len(envs) == len(images),
                "the other environments are listed with reason copy_has_changes", envs[1:])
        c.check("Commit the changes" in s.get("note", ""), "the note says how to test the change everywhere", s.get("note"))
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
        for name in names:
            r = subprocess.run([ctr(), "logs", "--tail", "5", name], capture_output=True, text=True)
            if r.returncode == 0:
                print(f"== runner {name.rsplit('-', 1)[1]} log (last 5 lines)")
                for line in (r.stdout + r.stderr).splitlines():
                    print("    " + line)
        if args.keep:
            print(f"kept: work folder {work}, containers {' '.join(names)}")
        else:
            for name in names:
                subprocess.run([ctr(), "rm", "-f", name], capture_output=True)
            shutil.rmtree(work, ignore_errors=True)
    print(f"\n{c.passed}/{c.passed + c.failed} checks passed")
    return 0 if c.failed == 0 else 1


if __name__ == "__main__":
    sys.exit(main())
