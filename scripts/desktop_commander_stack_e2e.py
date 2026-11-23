#!/usr/bin/env python3
"""Real-stack check of the opt-in Desktop Commander tools: a Go gateway, a Go node and the desktop-commander runner image.

Purpose: the dc_* tools (P2P-AI-Gateways/Go/internal/gateway/desktop_commander_tools.go) are unit-tested against a fake
node. This script runs the real parts together and calls the tools the way a client does
(docs/commands/desktop-commander-stack-e2e.md, docs/features/desktop-commander-upstream.md):

    gateway (native, loopback) <- node (native, Go) -> runner (Docker: no network, read-only, non-root)
                                                        +- desktop-commander (fixed client) -> upstream server (stdio)

Checks: the node and runner attach and the project is copied; the four tools are listed; dc_read_file reads a source
file and a PDF; dc_list_directory, dc_get_file_info and dc_search (contents and names) answer from the snapshot;
paths are shown relative to the workspace, not as the runner's folders; hostile arguments and the upstream server's
other tools are refused before anything runs. (A runner without the server getting no job is a unit test.)

Inputs: the checkout; --image (the desktop-commander-debian12 runner image), --keep (see the docs page). No environment variable is read.
Outputs: PASS/FAIL lines, a summary line and exit 0 (all passed), 1 (a check failed) or 2 (setup error).
Trust boundaries: the gateway, the node and the mock Ollama listen on 127.0.0.1 with ephemeral ports. The runner
container has no network; only its Unix socket folder and the gateway's public key (read-only) are mounted.

Security notes:
  - SECURITY: keys and tokens are generated per run with a CSPRNG (secrets), live in a 0700 mkdtemp folder and are
    never printed (CWE-532, CWE-798). The work folder and the containers are removed unless --keep.
  - SECURITY: subprocesses get argument lists, never a shell string (CWE-78); every child gets an environment built
    from scratch, PATH and HOME only (CWE-526). Image names are allow-listed (CWE-20).
  - SECURITY: the runner starts with the production hardening of deploy/peer-node/compose.yml: --network none,
    --read-only, --cap-drop ALL, no-new-privileges, non-root user, limits, tmpfs workspace (CIS Docker 5.x).
  - SECURITY: GATEWAY_EXEC=all applies to this throw-away loopback gateway only, whose keys exist for one run.
Dependencies: Python standard library; Go toolchain; Docker; Node.js 22.13+ for the node's workspace tool host; the
repo's test-only mock Ollama (deploy/mock_ollama.py). Linux only (Unix sockets shared with containers).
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
from test_matrix_stack_e2e import upload  # noqa: E402  (same folder)

# Container engine: docker or podman, from P2P_CONTAINER_ENGINE (docs/features/container-engines.md).
# SECURITY: container_engine.choose() returns one of two fixed command names, never text from the environment
# (CWE-78, CWE-88).
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import container_engine  # noqa: E402


def ctr() -> str:
    """The container engine command to run ("docker" or "podman"); Docker when neither is installed."""
    return container_engine.choose(fallback="docker")


ROOT = Path(__file__).resolve().parents[1]
GATEWAY_ID = "dc-e2e"
RUNNER_UID, RUNNER_GID = 10002, 10001  # the runner's user in deploy/peer-node/compose.yml
DEFAULT_IMAGE = "p2p-ai/sandbox:desktop-commander-debian12"
# SECURITY: allow-list for the values that reach a command line (CWE-20, CWE-78).
IMAGE_RE = re.compile(r"^[a-z0-9][a-z0-9._/-]{0,127}(:[A-Za-z0-9._-]{1,128})?(@sha256:[0-9a-f]{64})?$")

CALC = "def add(a, b):\n    return a + b\n\n\ndef sub(a, b):\n    return a - b\n"
README = "Desktop Commander e2e project\n"


def tiny_pdf(text: str) -> str:
    """A one-page PDF 1.4 with one line of text in Helvetica, built by hand (ASCII only, correct xref offsets)."""
    stream = f"BT /F1 18 Tf 72 720 Td ({text}) Tj ET"
    objs = ["<< /Type /Catalog /Pages 2 0 R >>",
            "<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
            "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>",
            f"<< /Length {len(stream)} >>\nstream\n{stream}\nendstream",
            "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>"]
    out, offsets = "%PDF-1.4\n", []
    for i, o in enumerate(objs, 1):
        offsets.append(len(out))
        out += f"{i} 0 obj\n{o}\nendobj\n"
    xref = len(out)
    out += f"xref\n0 {len(objs) + 1}\n0000000000 65535 f \n" + "".join(f"{o:010d} 00000 n \n" for o in offsets)
    out += f"trailer\n<< /Size {len(objs) + 1} /Root 1 0 R >>\nstartxref\n{xref}\n%%EOF\n"
    return out


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--image", default=DEFAULT_IMAGE, help=f"the desktop-commander runner image (default {DEFAULT_IMAGE})")
    ap.add_argument("--keep", action="store_true", help="keep the work folder and the runner containers")
    args = ap.parse_args()
    images = [args.image]
    if not IMAGE_RE.match(args.image):
        print("--image must be a lower-case image reference", file=sys.stderr)
        return 2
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
    for image in images:
        if subprocess.run([ctr(), "image", "inspect", image], capture_output=True).returncode != 0:
            print(f"runner image {image} is not on this host; build it first (docs/commands/desktop-commander-stack-e2e.md)",
                  file=sys.stderr)
            return 2

    work = Path(tempfile.mkdtemp(prefix="dc-e2e-"))  # SECURITY: 0700, unique (CWE-377)
    names = [f"p2p-dc-e2e-{os.getpid()}-{i}" for i in range(len(images))]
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
            cfg = {"node_name": f"dc-e2e-{i}", "gateway_url": f"http://127.0.0.1:{node_port}",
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

        # 6. A throw-away key and a small project with a source file, a README and a PDF, copied to the server's node.
        st, d, _ = call(G, "POST", "/v1/admin/keys", admin, {"name": "dc-e2e", "monthly_token_cap": 100000, "rps": 20})
        key = d.get("key", "")
        if not c.check(st == 201 and bool(key), "a throw-away key"):
            return 1
        st, d, _ = call(G, "POST", "/v1/projects", key, {"name": "dc-e2e"})
        pid = d.get("id", "")
        files = {"src/calc.py": CALC, "README.md": README, "docs/report.pdf": tiny_pdf("Quarterly report from the sandbox")}
        changes = [{"path": p, "file_id": upload(G, key, p.rsplit("/", 1)[-1], body)} for p, body in files.items()]
        st, d, text = call(G, "POST", f"/v1/projects/{pid}/workspace/commit", key, {"base_version": 0, "changes": changes})
        if not c.check(st == 200 and bool(pid) and all(ch["file_id"] for ch in changes), "a project with three committed files", text):
            return 1
        # Copy the project and wait until the runner answers a first call (its probe may still be running).
        def copied_to_dc() -> bool:
            if call(G, "POST", f"/v1/projects/{pid}/workspace/sync", key)[0] not in (200, 202):
                return False
            if not wait_for("copy ready", lambda: call(G, "GET", f"/v1/projects/{pid}/workspace/sync", key)[1].get("state") == "ready", 90, 1):
                return False
            st_, d_, _ = tool("dc_get_file_info", {"path": "README.md"})
            return st_ == 200
        def tool(name_: str, a: dict, timeout_ms: int = 60000):
            return call(G, "POST", f"/v1/projects/{pid}/workspace/tools/{name_}", key, {"arguments": a, "timeout_ms": timeout_ms},
                        timeout=200)
        ready = wait_for("copy and first call", copied_to_dc, 240, 5)
        if not c.check(bool(ready), "the project is copied to the node with the Desktop Commander runner"):
            return 1

        # 7. The four tools are listed for the project.
        st, d, _ = call(G, "GET", f"/v1/projects/{pid}/workspace/tools", key)
        listed = {x.get("name") for x in d.get("data", [])} if st == 200 else set()
        c.check({"dc_read_file", "dc_list_directory", "dc_get_file_info", "dc_search"} <= listed, "the four dc tools are listed",
                sorted(n for n in listed if str(n).startswith("dc_")))

        def out(d_: dict) -> str:
            s_ = d_.get("structured") or {}
            return str(s_.get("stdout", ""))

        # 8. Each tool answers from the snapshot.
        st, d, text = tool("dc_read_file", {"path": "src/calc.py"})
        c.check(st == 200 and "return a + b" in text and d.get("untrusted") is True, "dc_read_file reads a source file", text[:300])
        st, d, text = tool("dc_read_file", {"path": "docs/report.pdf"})
        c.check(st == 200 and "Quarterly report from the sandbox" in text, "dc_read_file reads the text of a PDF", text[:400])
        st, d, text = tool("dc_list_directory", {"depth": 3})
        c.check(st == 200 and all(s in text for s in ("[DIR] src", "src/calc.py", "README.md", "docs/report.pdf")),
                "dc_list_directory lists the snapshot", text[:400])
        st, d, text = tool("dc_get_file_info", {"path": "src/calc.py"})
        c.check(st == 200 and "lineCount: 6" in out(d), "dc_get_file_info gives the line count", text[:400])
        st, d, text = tool("dc_search", {"pattern": "return a - b", "literal": True})
        c.check(st == 200 and "calc.py:6" in out(d), "dc_search finds text in files", text[:400])
        st, d, text = tool("dc_search", {"pattern": "*.pdf", "search_type": "files"})
        c.check(st == 200 and "report.pdf" in text, "dc_search finds files by name", text[:400])
        st, d, text = tool("dc_list_directory", {})
        c.check(st == 200 and "/work" not in out(d) and "dc-home" not in out(d) and "calc.py" in out(d),
                "answers show workspace paths, not the runner's folders", out(d)[:300])

        # 9. Hostile arguments and the server's other tools are refused before anything runs.
        for name_, a, want, label in (
                ("dc_read_file", {"path": "../../etc/passwd"}, 400, "a path outside the workspace is refused"),
                ("dc_read_file", {"path": "README.md", "isUrl": True}, 400, "the server's URL mode is refused"),
                ("dc_search", {"pattern": "x", "includeHidden": True}, 400, "an upstream-only argument is refused"),
                ("dc_write_file", {"path": "x", "content": "y"}, 404, "the server's write tool is not a tool here"),
                ("dc_start_process", {"command": "id"}, 404, "the server's process tool is not a tool here")):
            st, _, text = tool(name_, a)
            c.check(st == want, label, (st, text[:200]))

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
