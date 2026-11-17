#!/usr/bin/env python3
"""Real-stack check of workspace_delta (delta_v1) on the Python node (the node TandemForge embeds), 2026-11-17.

Purpose: the Python node's delta is unit-tested against a mock gateway (P2P-AI-Nodes/Python/tests). This script runs
it against this checkout's real Go gateway, the way a project copy is used (docs/features/node-workspace-sync.md,
"Bringing changes back"; docs/commands/python-node-delta-e2e.md):

    client (this script)  ->  Go gateway (native, loopback; projects, workspace sync and delta)
                                  <- Python node (python3 -m p2pnode; workspace_root in the work folder)
                                       -> test-only mock Ollama (loopback; a node needs a model backend)

Checks: the node attaches; the gateway accepts it for a delta (it advertises delta_v1); a project with three files is copied to it; the copy on disk is
changed (one file edited, one added, one deleted: what a workspace tool or a job would do); POST sync/delta brings
the changes back as a new project version whose files on the gateway hold exactly those changes; a second delta
with nothing changed answers unchanged; the gateway copies the new version back to the node.

With --tools (tools_v1, added 2026-11-17) the node also runs the fs-workspace toolkit under Node.js 22.13+
(mcp_host, p2pnode/toolhost.py) and the gateway has GATEWAY_WORKSPACE_TOOLS on: the edit, add and delete are then made
through the gateway's POST /v1/projects/{id}/workspace/tools/{tool} instead of on disk, after checks that the node
offers the tools, that a read comes back marked untrusted and that a path out of the copy is refused.

Inputs: --python (the Python that runs the node; needs the node's requirements), --tools, --node (the Node.js binary
for --tools; default: the first "node" on PATH, resolved to an absolute path), --keep. No environment variable is
read. Linux, macOS or Windows. Outputs: PASS/FAIL lines, a summary line and exit 0 (all passed), 1 (a check failed) or 2 (setup error).
Trust boundaries: every listener is on 127.0.0.1 with an ephemeral port.

Security notes:
  - SECURITY: keys and tokens are generated per run with a CSPRNG (secrets), live in a 0700 mkdtemp folder and are
    never printed (CWE-532, CWE-798); the folder is removed unless --keep.
  - SECURITY: subprocesses get argument lists, never a shell string (CWE-78), and environments built from scratch
    (CWE-526).
  - SECURITY: editing the node's copy directly stands in for a workspace tool; it is the input the node must
    distrust, and the gateway re-hashes every uploaded file.
Dependencies: Python standard library; the Go toolchain; the node's Python requirements in --python. Linux, macOS
or Windows.
"""
from __future__ import annotations

import argparse
import json
import secrets
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT / "scripts"))
from shell_session_stack_e2e import Checks, call, child_env, free_port, wait_for  # noqa: E402

GATEWAY_ID = "py-delta-e2e"
FILES = {"src/app.py": b"def add(a, b):\n    return a - b\n", "README.md": b"# demo\n", "old.txt": b"remove me\n"}


def upload(G: str, key: str, name: str, data: bytes) -> str:
    """Upload one file to POST /v1/files (multipart) and return its id ("" on failure)."""
    boundary = "pd" + secrets.token_hex(8)
    body = (f"--{boundary}\r\nContent-Disposition: form-data; name=\"file\"; filename=\"{name}\"\r\n"
            f"Content-Type: application/octet-stream\r\n\r\n").encode() + data + f"\r\n--{boundary}--\r\n".encode()
    st, d, _ = call(G, "POST", "/v1/files", key, raw=body, ctype="multipart/form-data; boundary=" + boundary)
    return d.get("id", "") if st in (200, 201) else ""


def tool_edits(c: Checks, G: str, key: str, pid: str, copy: Path) -> bool:
    """Make the edit, add and delete through the gateway's workspace tools (tools_v1 on the Python node)."""
    def tool(name: str, arguments: dict) -> tuple[int, dict, str]:
        return call(G, "POST", f"/v1/projects/{pid}/workspace/tools/{name}", key, {"arguments": arguments})

    offered = wait_for("tools offered", lambda: (lambda r: r if r[0] == 200 and r[1].get("data") else None)(
        call(G, "GET", f"/v1/projects/{pid}/workspace/tools", key)), 30, 1)
    names = {t.get("name") for t in (offered[1].get("data", []) if offered else [])}
    if not c.check({"read_file", "write_file", "delete_path"} <= names,
                   "the gateway offers the Python node's workspace tools (it advertises tools_v1)", sorted(names)[:20]):
        return False
    st, d, text = tool("read_file", {"path": "src/app.py"})
    c.check(st == 200 and d.get("untrusted") is True and "a - b" in json.dumps(d.get("structured")),
            "read_file through the gateway returns the copy's file, marked untrusted", text[:300])
    st, d, text = tool("read_file", {"path": "../node.json"})
    # SECURITY: a path out of the copy is refused before it reaches any file (CWE-22).
    c.check(st == 400, "a path out of the copy is refused", (st, text[:200]))
    results = [tool("write_file", {"path": "src/app.py", "text": "def add(a, b):\n    return a + b\n"}),
               tool("write_file", {"path": "src/new.py", "text": "x = 1\n"}),
               tool("delete_path", {"path": "old.txt"})]
    ok = all(st_ == 200 and d_.get("is_error") is False for st_, d_, _ in results)
    c.check(ok, "write_file and delete_path run on the node's copy", [(st_, t_[:120]) for st_, _, t_ in results])
    c.check((copy / "src" / "app.py").read_bytes() == b"def add(a, b):\n    return a + b\n"
            and (copy / "src" / "new.py").exists() and not (copy / "old.txt").exists(),
            "the copy on the node's disk shows the tools' changes")
    return ok


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--python", default=sys.executable, help="a Python with the node's requirements")
    ap.add_argument("--keep", action="store_true", help="keep the work folder")
    ap.add_argument("--tools", action="store_true", help="make the changes with the node's workspace tools (tools_v1)")
    ap.add_argument("--node", default="", help="Node.js 22.13+ binary for --tools (default: node on PATH)")
    args = ap.parse_args()
    if shutil.which("go") is None:
        print("go is required", file=sys.stderr)
        return 2
    node_bin = ""
    if args.tools:
        # SECURITY: resolved once to an absolute path here; the node itself never searches the PATH (CWE-426).
        found = args.node or shutil.which("node") or ""
        node_bin = str(Path(found).resolve()) if found else ""
        if not node_bin:
            print("--tools needs Node.js 22.13+ (--node)", file=sys.stderr)
            return 2
    work = Path(tempfile.mkdtemp(prefix="py-delta-e2e-"))  # SECURITY: 0700, unique (CWE-377)
    procs, logs = [], []
    c = Checks()
    try:
        gw_bin = work / "gateway"
        r = subprocess.run(["go", "build", "-o", str(gw_bin), "./cmd/gateway"], cwd=ROOT / "P2P-AI-Gateways" / "Go",
                           capture_output=True, text=True)
        if r.returncode != 0:
            print(r.stderr[-2000:], file=sys.stderr)
            return 2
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

        py_path = str(ROOT / "P2P-AI-Nodes" / "Python")
        start("mock-ollama", [sys.executable, str(ROOT / "deploy" / "mock_ollama.py")],
              child_env(work, {"PYTHONPATH": py_path, "MOCK_OLLAMA_MODELS": "mock-model:1b",
                               "MOCK_OLLAMA_PORT": str(ol_port), "MOCK_OLLAMA_HOST": "127.0.0.1"}))
        ol = f"http://127.0.0.1:{ol_port}"
        if not wait_for("mock Ollama", lambda: call(ol, "GET", "/api/version", timeout=2)[0] == 200, 20):
            return 2
        gw = start("gateway", [str(gw_bin)], child_env(work, {
            "GATEWAY_LISTEN": f"127.0.0.1:{gw_port}", "GATEWAY_ID": GATEWAY_ID, "GATEWAY_ADMIN_KEY": admin,
            "GATEWAY_ENROLL_TOKEN": enroll, "GATEWAY_SIGNING_KEY": signing,
            "GATEWAY_NODE_LISTEN": f"127.0.0.1:{node_port}", "GATEWAY_NODE_KEY_FILE": str(work / "gateway-node.key"),
            "GATEWAY_NODE_PUBKEY_FILE": str(work / "gateway_public_key_hex"),
            "GATEWAY_ATTACHMENT_DIR": str(work / "attachments"), "GATEWAY_WORKSPACE_DIR": str(work / "workspaces"),
            "GATEWAY_WORKSPACE_SYNC": "true", **({"GATEWAY_WORKSPACE_TOOLS": "true"} if args.tools else {})}))
        G = f"http://127.0.0.1:{gw_port}"
        if not wait_for("gateway health", lambda: call(G, "GET", "/health", timeout=2)[0] == 200 or gw.poll() is not None, 30) \
                or gw.poll() is not None:
            print("the gateway did not start; run with --keep and read gateway.log", file=sys.stderr)
            return 2
        pub_file = work / "gateway_public_key_hex"
        pub = wait_for("gateway public key", lambda: pub_file.exists() and pub_file.read_text().strip(), 10)
        if not pub:
            return 2
        ws_root = work / "node-workspaces"
        cfg = {"node_name": "py-delta-e2e", "gateway_url": f"http://127.0.0.1:{node_port}", "gateway_id": GATEWAY_ID,
               "gateway_public_key_hex": pub, "identity_key_file": str(work / "node.key"),
               "enroll_token_file": str(work / "enroll.token"), "ollama_url": ol, "heartbeat_interval_s": 1,
               "status_listen": "", "workspace_root": str(ws_root), "workspace_max_bytes": 64 << 20,
               "max_cpu_util_pct": 100, "max_ram_util_pct": 100, "hardware": {"cpu_cores": 4, "ram_gb": 16}}
        if args.tools:
            cfg["mcp_host"] = {"enabled": True, "node_path": node_bin}
        (work / "node.json").write_text(json.dumps(cfg))
        (work / "node.json").chmod(0o600)
        start("node", [args.python, "-m", "p2pnode", "--config", str(work / "node.json")],
              child_env(work, {"PYTHONPATH": py_path}))

        def node_row() -> dict:
            st, d, _ = call(G, "GET", "/v1/admin/nodes/attached", admin, timeout=5)
            rows = d.get("data", d.get("nodes", [])) if isinstance(d, dict) else []
            return rows[0] if st == 200 and isinstance(rows, list) and rows else {}
        row = wait_for("node attached", node_row, 60, 1)
        if not c.check(bool(row), "the Python node attaches to the Go gateway"):
            return 1

        st, d, _ = call(G, "POST", "/v1/admin/keys", admin, {"name": "py-delta-e2e", "monthly_token_cap": 100000, "rps": 20})
        key = d.get("key", "")
        if not c.check(st == 201 and bool(key), "a throw-away key"):
            return 1
        st, d, _ = call(G, "POST", f"/v1/projects", key, {"name": "py-delta-e2e"})
        pid = d.get("id", "")
        changes = [{"path": p, "file_id": upload(G, key, p.rsplit("/", 1)[-1], b)} for p, b in FILES.items()]
        st, d, text = call(G, "POST", f"/v1/projects/{pid}/workspace/commit", key, {"base_version": 0, "changes": changes})
        if not c.check(st == 200 and bool(pid) and all(ch["file_id"] for ch in changes), "a project with three files", text):
            return 1
        synced = wait_for("copy request", lambda: call(G, "POST", f"/v1/projects/{pid}/workspace/sync", key)[0] in (200, 202), 60, 2)
        ready = synced and wait_for("copy ready", lambda: call(G, "GET", f"/v1/projects/{pid}/workspace/sync", key)[1].get("state") == "ready", 90, 1)
        if not c.check(bool(ready), "the project is copied to the Python node",
                       call(G, "GET", f"/v1/projects/{pid}/workspace/sync", key)[2][:400]):
            return 1
        copies = [p for p in ws_root.iterdir() if p.is_dir() and not p.name.startswith(".")]
        if not c.check(len(copies) == 1, "one copy on the node's disk", [p.name for p in copies]):
            return 1
        copy = copies[0]
        if args.tools:
            if not tool_edits(c, G, key, pid, copy):
                return 1
        else:
            # What a workspace tool or job would do on the node: edit, add, delete.
            (copy / "src" / "app.py").write_bytes(b"def add(a, b):\n    return a + b\n")
            (copy / "src" / "new.py").write_bytes(b"x = 1\n")
            (copy / "old.txt").unlink()

        def delta_state() -> dict:
            st_, d_, _ = call(G, "GET", f"/v1/projects/{pid}/workspace/sync", key)
            dl = d_.get("delta") if isinstance(d_, dict) else None
            return dl if isinstance(dl, dict) and dl.get("state") not in (None, "pending") else {}
        st, d, text = call(G, "POST", f"/v1/projects/{pid}/workspace/sync/delta", key)
        # The gateway answers 409 delta_unsupported unless the node advertises delta_v1, so this also checks the feature.
        c.check(st in (200, 202), "the gateway starts a collection from the Python node (it advertises delta_v1)", text[:300])
        res = wait_for("delta done", delta_state, 90, 1) or {}
        c.check(res.get("state") == "committed", "the changes come back as a new project version", res)
        st, d, _ = call(G, "GET", f"/v1/projects/{pid}/workspace/files", key)
        listed = {f["path"]: f for f in d.get("data", [])} if st == 200 else {}
        c.check(set(listed) == {"src/app.py", "src/new.py", "README.md"}, "the project now lists the edited, added and kept files",
                sorted(listed))
        st, _, body = call(G, "GET", f"/v1/projects/{pid}/workspace/files/src/app.py?download=1", key)
        c.check(st == 200 and "a + b" in body, "the edited file holds the node's change")
        st, _, body = call(G, "GET", f"/v1/projects/{pid}/workspace/files/src/new.py?download=1", key)
        c.check(st == 200 and body == "x = 1\n", "the added file came back")
        # The gateway copies the committed version back to the node; then nothing is left to send.
        again = wait_for("copy ready again", lambda: call(G, "GET", f"/v1/projects/{pid}/workspace/sync", key)[1].get("state") == "ready", 90, 1)
        c.check(bool(again), "the gateway copies the new version back to the node")
        st, d, text = call(G, "POST", f"/v1/projects/{pid}/workspace/sync/delta", key)
        res2 = wait_for("second delta", lambda: (lambda x: x if x and x is not res and x != res else {})(delta_state()), 90, 1) or {}
        c.check(st in (200, 202) and res2.get("state") == "unchanged", "a second collection finds nothing changed",
                (st, res2, text[:200]))
        node_log = (work / "node.log").read_text(errors="replace")
        c.check("sent 2 changed file(s), 1 deleted" in node_log, "the node logged the collection (ids and counts only)")
        c.check(key not in node_log and admin not in node_log, "no key in the node's log")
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
        if args.keep:
            print(f"kept: {work}", flush=True)
        else:
            shutil.rmtree(work, ignore_errors=True)
    print(f"SUMMARY: {c.passed} passed, {c.failed} failed", flush=True)
    return 0 if c.failed == 0 else 1


if __name__ == "__main__":
    sys.exit(main())
