#!/usr/bin/env python3
"""Native end-to-end check of embeddings on an attached node (docs/commands/embed-e2e.md).

Purpose: NODE-SPEC 3.2 "Embeddings" (2026-11-12) added the signed `embed` command. The unit tests check the node
against a mock gateway and the gateway against a fake node; this script runs the real Go gateway, a real node
(--node go|python|typescript|rust|cpp) and the test-only mock Ollama, and checks what a client sees:

    node lists "embed_v1"  ->  GET /v1/models/<m> says embeddings: true
    ->  POST /v1/embeddings, /api/embed and /api/embeddings return the backend's vectors through the node

The mock answers /api/embed with [len(input), 0.5, -1] per input (deploy/mock_ollama.py), so the values prove the
vectors came from the node's backend, packed as float32 and unpacked by the gateway. A node that does not list
`embed_v1` yet makes the first check fail with a clear message.

Inputs: the checkout; --node, --cpp-bin, --keep.
Outputs: PASS/FAIL lines and a summary; exit 0 when every check passed, 1 otherwise, 2 on a setup error.
Trust boundaries: loopback only, ephemeral ports; keys and tokens are generated per run with a CSPRNG, kept in a 0700
temp folder and never printed (CWE-532).
Security notes: argument lists only, never a shell (CWE-78); children get an environment built from scratch
(selftrain_e2e.child_env, CWE-526); every child is terminated in a finally block.
Dependencies: Python standard library and the helpers of scripts/selftrain_e2e.py (same toolchain needs per --node).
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

sys.path.insert(0, str(Path(__file__).resolve().parent))
from selftrain_e2e import ROOT, Checks, build, child_env, free_port, http, node_command, wait_for  # noqa: E402

# Nodes that answer the model_info command (capabilities feature "model_info_v1").
MODEL_INFO_NODES = ("go", "python", "typescript", "rust", "cpp")
MODEL = "mock-embed:1b"  # installed and loaded in the mock from the start
GATEWAY_ID = "embed-e2e"


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--node", choices=("go", "python", "typescript", "rust", "cpp"), default="go")
    ap.add_argument("--cpp-bin", type=Path, default=None, help="with --node cpp: an already built p2pnode binary")
    ap.add_argument("--keep", action="store_true", help="keep the work folder (logs, config) and print its path")
    args = ap.parse_args()
    if shutil.which("go") is None:
        print("the Go toolchain is required", file=sys.stderr)
        return 2
    work = Path(tempfile.mkdtemp(prefix="embed-e2e-"))  # SECURITY: 0700, unique
    procs: list[subprocess.Popen] = []
    logs = []
    c = Checks()
    try:
        built = build(args.node, args.cpp_bin, work)
        if built is None:
            return 2
        gw_bin, node_bin = built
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

        ol_env = child_env(work, {"PYTHONPATH": str(ROOT / "P2P-AI-Nodes" / "Python"), "MOCK_OLLAMA_MODELS": MODEL,
                                  "MOCK_OLLAMA_PORT": str(ol_port), "MOCK_OLLAMA_HOST": "127.0.0.1"})
        start("mock-ollama", [sys.executable, str(ROOT / "deploy" / "mock_ollama.py")], ol_env, ROOT / "deploy")
        ol_url = f"http://127.0.0.1:{ol_port}"
        if not wait_for("mock Ollama", lambda: http(ol_url + "/api/version")[0] == 200, 20):
            return 2
        gw_env = child_env(work, {
            "GATEWAY_LISTEN": f"127.0.0.1:{gw_port}", "GATEWAY_ID": GATEWAY_ID, "GATEWAY_ADMIN_KEY": admin,
            "GATEWAY_ENROLL_TOKEN": enroll, "GATEWAY_SIGNING_KEY": signing, "GATEWAY_NODE_LISTEN": f"127.0.0.1:{node_port}",
            "GATEWAY_NODE_KEY_FILE": str(work / "gateway-node.key"), "GATEWAY_NODE_PUBKEY_FILE": str(work / "gateway_public_key_hex"),
            "GATEWAY_ATTACHMENT_DIR": str(work / "attachments"), "GATEWAY_WORKSPACE_DIR": str(work / "workspaces")})
        gw = start("gateway", [str(gw_bin)], gw_env, work)
        gw_url = f"http://127.0.0.1:{gw_port}"
        if not wait_for("gateway health", lambda: http(gw_url + "/health")[0] == 200 or gw.poll() is not None, 30) or gw.poll() is not None:
            print("the gateway did not start; see gateway.log with --keep", file=sys.stderr)
            return 2
        pub = wait_for("gateway public key file", lambda: (work / "gateway_public_key_hex").exists() and (work / "gateway_public_key_hex").read_text().strip(), 10)
        if not pub:
            return 2
        cfg = {"node_name": "embed-node", "gateway_url": f"http://127.0.0.1:{node_port}", "gateway_id": GATEWAY_ID,
               "gateway_public_key_hex": pub, "identity_key_file": str(work / "node.key"), "enroll_token_file": str(token_file),
               "ollama_url": ol_url, "heartbeat_interval_s": 1, "status_listen": f"127.0.0.1:{st_port}",
               "max_cpu_util_pct": 100, "max_ram_util_pct": 100, "hardware": {"cpu_cores": 4, "ram_gb": 16},
               "allowed_models": [MODEL]}
        (work / "node.json").write_text(json.dumps(cfg))
        (work / "node.json").chmod(0o600)
        argv, env = node_command(args.node, node_bin, work, work / "node.json")
        start("node", argv, env, work)

        def gw_node():
            _, st = http(gw_url + "/v1/status", key=admin)
            return next((n for n in (st or {}).get("nodes") or [] if str(n.get("name", "")).startswith("embed-node")), None)

        def gw_node():
            _, st = http(gw_url + "/v1/status", key=admin)
            return next((n for n in (st or {}).get("nodes") or [] if str(n.get("name", "")).startswith("embed-node")), None)

        first = wait_for("node online with the model", lambda: MODEL in (((gw_node() or {}).get("online") and gw_node() or {}).get("models") or []), 30)
        c.check(bool(first), "gateway: the node attached, is online and serves the model")
        if not first:
            return 1
        # A user key: embeddings are metered like chat, and the admin key skips the rate limit.
        st, k = http(gw_url + "/v1/admin/keys", method="POST", key=admin, body={"name": "embed-e2e"})
        user = (k or {}).get("key", "")
        c.check(st in (200, 201) and bool(user), "gateway: a user key was created")
        _, m = http(gw_url + "/v1/models/" + MODEL, key=user)
        c.check(((m or {}).get("p2p") or {}).get("embeddings") is True,
                "catalog: the model offers embeddings (the node lists embed_v1)")

        st, r = http(gw_url + "/v1/embeddings", method="POST", key=user, timeout=60,
                     body={"model": MODEL, "input": ["abcd", "ab"], "dimensions": 5})
        data = (r or {}).get("data") or []
        vecs = [d.get("embedding") for d in data if isinstance(d, dict)]
        c.check(st == 200 and vecs == [[4.0, 0.5, -1.0, 0.0, 0.0], [2.0, 0.5, -1.0, 0.0, 0.0]],
                f"POST /v1/embeddings: two vectors from the node's backend ({st})")
        c.check(((r or {}).get("usage") or {}).get("prompt_tokens") == 2, "POST /v1/embeddings: the backend's token count")

        st, r = http(gw_url + "/api/embed", method="POST", key=user, timeout=60,
                     body={"model": MODEL, "input": "xyz", "truncate": True, "options": {"num_ctx": 512}})
        c.check(st == 200 and (r or {}).get("embeddings") == [[3.0, 0.5, -1.0]], f"POST /api/embed ({st})")

        st, r = http(gw_url + "/api/embeddings", method="POST", key=user, timeout=60, body={"model": MODEL, "prompt": "q"})
        c.check(st == 200 and (r or {}).get("embedding") == [1.0, 0.5, -1.0], f"POST /api/embeddings ({st})")

        # /api/show: a node with "model_info_v1" gives the allow-listed metadata; nothing from the modelfile,
        # template, licence or tokenizer reaches the client (NODE-SPEC 3.2 "Model metadata", CWE-200).
        st, r = http(gw_url + "/api/show", method="POST", key=user, timeout=60, body={"model": MODEL})
        r = r or {}
        raw = json.dumps(r)
        clean = not any(w in raw for w in ("modelfile", "template", "licen", "tokenizer", "/root/"))
        if args.node in MODEL_INFO_NODES:
            ok = (r.get("details") or {}).get("family") == "llama" and \
                (r.get("model_info") or {}).get("llama.context_length") == 131072 and r.get("capabilities") == ["completion", "tools"]
            c.check(st == 200 and ok and clean, f"POST /api/show: the node's allow-listed metadata ({st})")
        else:
            c.check(st == 200 and r.get("details") == {} and clean, f"POST /api/show: the minimal answer, this node has no model_info ({st})")

        st, _ = http(gw_url + "/v1/embeddings", method="POST", key=user, timeout=60, body={"model": "not-there:1b", "input": "x"})
        # Without a model catalog file an unknown name is 503 (no node serves it); with one it is 404.
        c.check(st in (404, 503), f"a model no node serves is refused ({st})")
        # SECURITY: the input text never reaches a log (CWE-532).
        leaked = [f.name for f in work.glob("*.log") if b"abcd" in f.read_bytes() or b"xyz" in f.read_bytes()]
        c.check(not leaked, f"no input text in the gateway, node or mock logs {leaked or ''}")
        print(f"embed-e2e ({args.node} node): {c.passed} passed, {c.failed} failed")
        return 0 if c.failed == 0 and c.passed > 0 else 1
    finally:
        for p in procs:
            if p.poll() is None:
                p.terminate()
        for p in procs:
            try:
                p.wait(10)
            except subprocess.TimeoutExpired:
                p.kill()
        for log in logs:
            log.close()
        if args.keep:
            print(f"work folder kept: {work}")
        else:
            shutil.rmtree(work, ignore_errors=True)


if __name__ == "__main__":
    sys.exit(main())
