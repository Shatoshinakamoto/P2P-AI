#!/usr/bin/env python3
"""Native end-to-end check that a node stays routable while it downloads a model (docs/commands/pull-heartbeat-e2e.md).

Purpose: NODE-SPEC 3.2 "Model commands" (2026-11-12) moved load_model off the heartbeat loop in all five nodes. The
node unit tests check that against mocks of the gateway; this script runs the real Go gateway against a real node
(--node go|python|typescript|rust|cpp) and a slow pull, and checks what an operator sees:

    admin POST /api/pull (signed load_model to the node)  ->  the node downloads for --pull-seconds
    ->  GET /v1/status shows the node online the whole time  ->  the pull succeeds and the model is routed

The gateway's heartbeat timeout is set to 6 s and the node heartbeats every second, so a node whose loop waited for
the download (the old behaviour) would show offline within seconds and fail the check. The model backend is the
test-only mock Ollama (deploy/mock_ollama.py with MOCK_OLLAMA_SLOW_PULL_S): nothing is downloaded, the pull is a
stream of progress lines 0.5 s apart.

Inputs: the checkout; --node, --cpp-bin, --pull-seconds (10-600, default 60), --keep.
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
import threading
import time
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from selftrain_e2e import ROOT, Checks, build, child_env, free_port, http, node_command, wait_for  # noqa: E402

MODEL = "mock-model:1b"  # installed and loaded in the mock from the start
PULL_MODEL = "mock-big:70b"  # pulled during the run
PULL_DIGEST = "e" * 64  # the mock's fixed pull digest
GATEWAY_ID = "pull-heartbeat-e2e"


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--node", choices=("go", "python", "typescript", "rust", "cpp"), default="go")
    ap.add_argument("--cpp-bin", type=Path, default=None, help="with --node cpp: an already built p2pnode binary")
    ap.add_argument("--pull-seconds", type=int, default=60, help="how long the mock download takes (10-600, default 60)")
    ap.add_argument("--keep", action="store_true", help="keep the work folder (logs, config) and print its path")
    args = ap.parse_args()
    if not 10 <= args.pull_seconds <= 600:
        print("--pull-seconds must be 10-600", file=sys.stderr)
        return 2
    if shutil.which("go") is None:
        print("the Go toolchain is required", file=sys.stderr)
        return 2
    work = Path(tempfile.mkdtemp(prefix="pull-heartbeat-e2e-"))  # SECURITY: 0700, unique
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
                                  "MOCK_OLLAMA_PORT": str(ol_port), "MOCK_OLLAMA_HOST": "127.0.0.1",
                                  "MOCK_OLLAMA_SLOW_PULL_S": str(args.pull_seconds)})
        start("mock-ollama", [sys.executable, str(ROOT / "deploy" / "mock_ollama.py")], ol_env, ROOT / "deploy")
        ol_url = f"http://127.0.0.1:{ol_port}"
        if not wait_for("mock Ollama", lambda: http(ol_url + "/api/version")[0] == 200, 20):
            return 2
        # A 6 s heartbeat timeout: a node that stops heartbeating during the pull goes offline almost at once.
        gw_env = child_env(work, {
            "GATEWAY_LISTEN": f"127.0.0.1:{gw_port}", "GATEWAY_ID": GATEWAY_ID, "GATEWAY_ADMIN_KEY": admin,
            "GATEWAY_ENROLL_TOKEN": enroll, "GATEWAY_SIGNING_KEY": signing, "GATEWAY_NODE_LISTEN": f"127.0.0.1:{node_port}",
            "GATEWAY_NODE_KEY_FILE": str(work / "gateway-node.key"), "GATEWAY_NODE_PUBKEY_FILE": str(work / "gateway_public_key_hex"),
            "GATEWAY_ATTACHMENT_DIR": str(work / "attachments"), "GATEWAY_WORKSPACE_DIR": str(work / "workspaces"),
            "GATEWAY_HEARTBEAT_TIMEOUT_SEC": "6"})
        gw = start("gateway", [str(gw_bin)], gw_env, work)
        gw_url = f"http://127.0.0.1:{gw_port}"
        if not wait_for("gateway health", lambda: http(gw_url + "/health")[0] == 200 or gw.poll() is not None, 30) or gw.poll() is not None:
            print("the gateway did not start; see gateway.log with --keep", file=sys.stderr)
            return 2
        pub = wait_for("gateway public key file", lambda: (work / "gateway_public_key_hex").exists() and (work / "gateway_public_key_hex").read_text().strip(), 10)
        if not pub:
            return 2
        # The node allows the pulled model and pulls within a 100 GB quota (NODE-SPEC 4.1).
        cfg = {"node_name": "pull-node", "gateway_url": f"http://127.0.0.1:{node_port}", "gateway_id": GATEWAY_ID,
               "gateway_public_key_hex": pub, "identity_key_file": str(work / "node.key"), "enroll_token_file": str(token_file),
               "ollama_url": ol_url, "heartbeat_interval_s": 1, "status_listen": f"127.0.0.1:{st_port}",
               "max_cpu_util_pct": 100, "max_ram_util_pct": 100, "hardware": {"cpu_cores": 4, "ram_gb": 16},
               "allowed_models": [MODEL, PULL_MODEL], "allow_pull": True, "max_model_disk_gb": 100}
        (work / "node.json").write_text(json.dumps(cfg))
        (work / "node.json").chmod(0o600)
        argv, env = node_command(args.node, node_bin, work, work / "node.json")
        start("node", argv, env, work)

        def gw_node():
            _, st = http(gw_url + "/v1/status", key=admin)
            return next((n for n in (st or {}).get("nodes") or [] if str(n.get("name", "")).startswith("pull-node")), None)

        first = wait_for("node online at the gateway", lambda: (gw_node() or {}).get("online") and gw_node(), 30)
        c.check(bool(first), "gateway: the node attached and is online")
        if not first:
            return 1
        _, nst = http(f"http://127.0.0.1:{st_port}/status")
        peer = (nst or {}).get("peer_id", "")
        c.check(len(peer) == 40, "node: status server reports its peer id")

        answer: dict = {}

        def pull():
            answer["r"] = http(gw_url + "/api/pull", method="POST", key=admin, timeout=args.pull_seconds + 120,
                               body={"model": PULL_MODEL, "digest": "sha256:" + PULL_DIGEST, "peer_ids": [peer]})

        t = threading.Thread(target=pull, daemon=True)
        t0 = time.monotonic()
        t.start()
        samples, offline = 0, 0
        while t.is_alive() and time.monotonic() - t0 < args.pull_seconds + 120:
            n = gw_node()
            samples += 1
            if not (n or {}).get("online"):
                offline += 1
            time.sleep(1)
        t.join(5)
        took = time.monotonic() - t0
        status, body = answer.get("r", (0, None))
        c.check(status == 200 and (body or {}).get("status") == "success",
                f"gateway: the pull succeeded ({status}, {(body or {}).get('status')}, {took:.0f} s)")
        c.check(took >= args.pull_seconds * 0.8, "the pull really took about --pull-seconds (the mock streamed it)")
        c.check(samples >= args.pull_seconds * 0.8 and offline == 0,
                f"gateway: the node stayed online during the download ({samples} samples, {offline} offline)")
        routed = wait_for("pulled model routed", lambda: PULL_MODEL in ((gw_node() or {}).get("models") or []), 15)
        c.check(bool(routed), "gateway: the pulled model is listed for the node afterwards")
        print(f"pull-heartbeat-e2e ({args.node} node): {c.passed} passed, {c.failed} failed")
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
