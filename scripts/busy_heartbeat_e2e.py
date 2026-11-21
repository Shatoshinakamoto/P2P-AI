#!/usr/bin/env python3
"""Native end-to-end check that nodes stay routed while they run slow, real model jobs (docs/commands/busy-heartbeat-e2e.md).

Purpose: the first real-model load runs of 2026-11-17 (HistoryTest/runs/2026-11-17_124415Z_load_119d06e, Python nodes,
9 of 103 requests answered; 2026-11-17_130730Z_load_119d06e, Go nodes, 2 of 50) showed the gateway failing jobs and
taking nodes out of routing while they were busy with a model that needs several seconds per answer. Every earlier
soak and chaos run used the mock Ollama, which answers at once, so this was never seen. This script runs the real Go
gateway with two real nodes (--node go|python|typescript|rust|cpp) against a REAL Ollama on loopback and a small
model, sends concurrent chat requests that each take seconds, and checks what a user and an operator see:

    clients --(N parallel /v1/chat/completions)--> gateway --(signed run_inference)--> node A / node B --> Ollama

  * every request is answered 200 (a 503 "no capacity" while both nodes are full is retried a second later);
  * the gateway never logs that a node "did not heartbeat again" or "did not acknowledge a job" (the false
    departures that caused the 502s), and both nodes are online at every sample.

The gateway runs with its defaults (heartbeat timeout 30 s, acknowledgement timeout 5 s) and the nodes heartbeat every
second, as in deploy/compose.yml, so the timing matches the Compose stack the load runs used.

Inputs: the checkout; --node, --cpp-bin, --ollama-url (loopback only), --model (must already be pulled), --clients,
--requests, --max-tokens, --guard, --keep. --guard puts deploy/ollama_guard.py with its default limits between the
nodes and Ollama (the host-Ollama Compose stack) and checks it refused nothing. --mock-busy S replaces the real Ollama with the test-only mock in busy-model mode
(deploy/mock_ollama.py MOCK_OLLAMA_BUSY_S): each answer takes S seconds and status reads wait while one runs, the
behaviour the PC runs showed, so the check runs in CI without a model.
Outputs: PASS/FAIL lines and a summary; exit 0 when every check passed, 1 otherwise, 2 on a setup error.
Trust boundaries: loopback only, ephemeral ports; the Ollama URL must be a loopback http URL (no LAN or internet host,
CWE-918). Keys and tokens are generated per run with a CSPRNG, kept in a 0700 temp folder and never printed (CWE-532).
Security notes: argument lists only, never a shell (CWE-78); children get an environment built from scratch
(selftrain_e2e.child_env, CWE-526); every child is terminated in a finally block; nothing is pulled.
Dependencies: Python standard library and the helpers of scripts/selftrain_e2e.py (same toolchain needs per --node).
"""
from __future__ import annotations

import argparse
import json
import re
import secrets
import shutil
import subprocess
import sys
import tempfile
import threading
import time
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from selftrain_e2e import (MODEL_NAME, ROOT, Checks, build, child_env, free_port, http,  # noqa: E402
                           loopback_ollama_url, node_command, wait_for)

GATEWAY_ID = "busy-heartbeat-e2e"
MOCK_MODEL = "mock-model:1b"  # with --mock-busy: installed and loaded in the mock from the start
#: The gateway log lines of a false departure (node_attach.go); none may appear while the nodes are only busy.
DEPARTED = re.compile(r"did not heartbeat again|did not acknowledge a job|closed its held heartbeat")
#: A prompt that makes a small model write for several seconds (the answer is capped by --max-tokens). Each request
#: adds its number, so no two prompts are the same: a fully cached identical prompt left Ollama 0.40.16 streams open
#: after their last token in the first cloud trial (an Ollama quirk, not what this script tests).
PROMPT = "Write a detailed, step by step explanation of how a lighthouse keeper's day goes, in at least 300 words."


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--node", choices=("go", "python", "typescript", "rust", "cpp"), default="python")
    ap.add_argument("--cpp-bin", type=Path, default=None, help="with --node cpp: an already built p2pnode binary")
    ap.add_argument("--ollama-url", default="http://127.0.0.1:11434", help="a loopback Ollama (default %(default)s)")
    ap.add_argument("--model", default="qwen2.5:0.5b", help="an already pulled model (default %(default)s)")
    ap.add_argument("--clients", type=int, default=4, help="parallel clients, 1-16 (default 4)")
    ap.add_argument("--requests", type=int, default=24, help="total requests, 1-1000 (default 24)")
    ap.add_argument("--max-tokens", type=int, default=300, help="answer cap per request, 16-4096 (default 300)")
    ap.add_argument("--mock-busy", type=int, default=0, metavar="S",
                    help="use the test-only mock Ollama in busy-model mode instead (1-120 s per answer; status reads "
                         "wait while a generation runs, as the PC runs showed); no real model needed")
    ap.add_argument("--mock-tags-ms", type=int, default=0, metavar="MS",
                    help="with --mock-busy: every /api/tags takes MS ms, 0-10000 (the PC's many-model Ollama: about 2300)")
    ap.add_argument("--mock-no-stall", action="store_true",
                    help="with --mock-busy: status reads answer at once while a stream runs (the real Ollama of the PC)")
    ap.add_argument("--guard", action="store_true",
                    help="put deploy/ollama_guard.py (its default limits) between the nodes and Ollama, as the host-Ollama "
                         "Compose stack does, and check that it refused nothing")
    ap.add_argument("--keep", action="store_true", help="keep the work folder (logs, config) and print its path")
    args = ap.parse_args()
    # SECURITY: allow-listed ranges and formats for every option (CWE-20); the Ollama URL is loopback only (CWE-918).
    if not (1 <= args.clients <= 16 and 1 <= args.requests <= 1000 and 16 <= args.max_tokens <= 4096
            and 0 <= args.mock_busy <= 120 and 0 <= args.mock_tags_ms <= 10000):
        print("--clients 1-16, --requests 1-1000, --max-tokens 16-4096, --mock-busy 0-120, --mock-tags-ms 0-10000", file=sys.stderr)
        return 2
    if args.mock_busy:
        args.model = MOCK_MODEL
        ol_url = f"http://127.0.0.1:{free_port()}"
    else:
        ol_url = loopback_ollama_url(args.ollama_url)
    if ol_url is None or not MODEL_NAME.match(args.model):
        print("--ollama-url must be a loopback http URL and --model a valid model name", file=sys.stderr)
        return 2
    if shutil.which("go") is None:
        print("the Go toolchain is required", file=sys.stderr)
        return 2
    if not args.mock_busy:
        st, tags = http(ol_url + "/api/tags", timeout=10)
        if st != 200 or args.model not in {m.get("name") for m in (tags or {}).get("models") or []}:
            print(f"Ollama at {ol_url} is not reachable or does not have {args.model} (nothing is pulled)", file=sys.stderr)
            return 2
    work = Path(tempfile.mkdtemp(prefix="busy-heartbeat-e2e-"))  # SECURITY: 0700, unique
    procs: list[subprocess.Popen] = []
    logs = []
    c = Checks()
    try:
        built = build(args.node, args.cpp_bin, work)
        if built is None:
            return 2
        gw_bin, node_bin = built
        admin, enroll, signing = (secrets.token_hex(24) for _ in range(3))
        gw_port, node_port = free_port(), free_port()
        token_file = work / "enroll.token"
        token_file.write_text(enroll)
        token_file.chmod(0o600)

        def start(name: str, argv: list[str], env: dict, cwd: Path) -> subprocess.Popen:
            log = open(work / f"{name}.log", "wb")
            logs.append(log)
            p = subprocess.Popen(argv, cwd=cwd, env=env, stdin=subprocess.DEVNULL, stdout=log, stderr=subprocess.STDOUT)
            procs.append(p)
            return p

        if args.mock_busy:
            port = ol_url.rsplit(":", 1)[1]
            ol_env = child_env(work, {"PYTHONPATH": str(ROOT / "P2P-AI-Nodes" / "Python"), "MOCK_OLLAMA_MODELS": MOCK_MODEL,
                                      "MOCK_OLLAMA_PORT": port, "MOCK_OLLAMA_HOST": "127.0.0.1",
                                      "MOCK_OLLAMA_BUSY_S": str(args.mock_busy),
                                      "MOCK_OLLAMA_TAGS_MS": str(args.mock_tags_ms),
                                      "MOCK_OLLAMA_BUSY_STALL": "0" if args.mock_no_stall else "1"})
            start("mock-ollama", [sys.executable, str(ROOT / "deploy" / "mock_ollama.py")], ol_env, ROOT / "deploy")
            if not wait_for("mock Ollama", lambda: http(ol_url + "/api/version")[0] == 200, 20):
                return 2
        node_ol_url = ol_url
        if args.guard:
            # The guard of deploy/compose.host-ollama.yml with its default rate, burst and in-flight limits. Added
            # 2026-11-21: on the PC the Go nodes' status reads used up those limits and chat calls were refused 429.
            # GUARD_HOST_ONLY=0 is needed because the upstream here is a loopback port, not host.docker.internal.
            g_port = free_port()
            g_env = child_env(work, {"GUARD_UPSTREAM": ol_url, "GUARD_HOST_ONLY": "0", "GUARD_LISTEN": f"127.0.0.1:{g_port}"})
            start("ollama-guard", [sys.executable, "-I", str(ROOT / "deploy" / "ollama_guard.py")], g_env, ROOT / "deploy")
            node_ol_url = f"http://127.0.0.1:{g_port}"
            if not wait_for("ollama-guard", lambda: http(node_ol_url + "/api/version")[0] == 200, 20):
                return 2
        # Gateway defaults for every liveness setting (heartbeat timeout 30 s, acknowledgement timeout 5 s); only the
        # per-key limits are raised so the clients of this run are not shed (test only).
        gw_env = child_env(work, {
            "GATEWAY_LISTEN": f"127.0.0.1:{gw_port}", "GATEWAY_ID": GATEWAY_ID, "GATEWAY_ADMIN_KEY": admin,
            "GATEWAY_ENROLL_TOKEN": enroll, "GATEWAY_SIGNING_KEY": signing, "GATEWAY_NODE_LISTEN": f"127.0.0.1:{node_port}",
            "GATEWAY_NODE_KEY_FILE": str(work / "gateway-node.key"), "GATEWAY_NODE_PUBKEY_FILE": str(work / "gateway_public_key_hex"),
            "GATEWAY_ATTACHMENT_DIR": str(work / "attachments"), "GATEWAY_WORKSPACE_DIR": str(work / "workspaces"),
            "GATEWAY_KEY_RATE_RPS": "100", "GATEWAY_KEY_RATE_BURST": "200", "GATEWAY_MAX_CONCURRENT_PER_KEY": "64"})
        gw = start("gateway", [str(gw_bin)], gw_env, work)
        gw_url = f"http://127.0.0.1:{gw_port}"
        if not wait_for("gateway health", lambda: http(gw_url + "/health")[0] == 200 or gw.poll() is not None, 30) or gw.poll() is not None:
            print("the gateway did not start; see gateway.log with --keep", file=sys.stderr)
            return 2
        pub = wait_for("gateway public key file", lambda: (work / "gateway_public_key_hex").exists() and (work / "gateway_public_key_hex").read_text().strip(), 10)
        if not pub:
            return 2
        names = ["busy-a", "busy-b"]
        for i, name in enumerate(names):
            # Two nodes sharing the one Ollama, as node and node-b share the host Ollama in compose.load-real.yml.
            # Heartbeat every second (the Compose default), at most two jobs at a time per node (the Python node's
            # default; a second job queued behind a running one is what failed both on the PC), own status port.
            cfg = {"node_name": name, "gateway_url": f"http://127.0.0.1:{node_port}", "gateway_id": GATEWAY_ID,
                   "gateway_public_key_hex": pub, "identity_key_file": str(work / f"{name}.key"),
                   "enroll_token_file": str(token_file), "ollama_url": node_ol_url, "heartbeat_interval_s": 1,
                   "status_listen": f"127.0.0.1:{free_port()}",
                   "max_cpu_util_pct": 100, "max_ram_util_pct": 100, "hardware": {"cpu_cores": 4, "ram_gb": 16},
                   "allowed_models": [args.model], "auto_load": True, "max_concurrent_jobs": 2,
                   "rate_limit_per_min": 10000}
            cfg_path = work / f"{name}.json"
            cfg_path.write_text(json.dumps(cfg))
            cfg_path.chmod(0o600)
            argv, env = node_command(args.node, node_bin, work, cfg_path)
            start(name, argv, env, work)

        def gw_nodes():
            _, st = http(gw_url + "/v1/status", key=admin)
            return [n for n in (st or {}).get("nodes") or [] if str(n.get("name", "")).startswith("busy-")]

        def both_ready():
            ns = gw_nodes()
            return len(ns) == 2 and all(n.get("online") and args.model in (n.get("models") or []) for n in ns)

        c.check(bool(wait_for("both nodes online with the model", both_ready, 120)),
                "gateway: both nodes attached, online and serving the model")
        # A throwaway API key for the clients (never printed).
        st, kb = http(gw_url + "/v1/admin/keys", method="POST", key=admin, body={"name": "busy-e2e"})
        key = (kb or {}).get("key", "")
        if st not in (200, 201) or not key:
            print(f"could not create an API key ({st})", file=sys.stderr)
            return 2
        mark = (work / "gateway.log").stat().st_size  # departures before the load (start-up) are not counted

        lock = threading.Lock()
        results: list[tuple[int, float]] = []
        refusals = [0]  # 503 no-capacity answers that were retried
        todo = list(range(args.requests))

        def client(n: int):
            while True:
                with lock:
                    if not todo:
                        return
                    req_no = todo.pop()
                # A 503 "no capacity" (both nodes full) is retried after a second, as a polite client does, for at
                # most 300 s; it is counted, but only the final answer of a request is its result.
                end = time.monotonic() + 300
                while True:
                    t0 = time.monotonic()
                    st, _ = http(gw_url + "/v1/chat/completions", method="POST", key=key, timeout=600,
                                 body={"model": args.model, "stream": n % 2 == 1, "max_tokens": args.max_tokens,
                                       "messages": [{"role": "user", "content": f"{PROMPT} (Request {req_no}.)"}]})
                    if st != 503 or time.monotonic() > end:
                        break
                    with lock:
                        refusals[0] += 1
                    time.sleep(1)
                with lock:
                    results.append((st, time.monotonic() - t0))

        threads = [threading.Thread(target=client, args=(i,), daemon=True) for i in range(args.clients)]
        t0 = time.monotonic()
        for t in threads:
            t.start()
        samples, offline = 0, 0
        while any(t.is_alive() for t in threads) and time.monotonic() - t0 < 3600:
            ns = gw_nodes()
            samples += 1
            offline += sum(1 for n in ns if not n.get("online")) + (2 - len(ns))
            time.sleep(1)
        took = time.monotonic() - t0
        ok = [d for s, d in results if s == 200]
        bad = sorted({s for s, _ in results if s != 200})
        lat = sorted(ok)
        p50 = lat[len(lat) // 2] if lat else 0.0
        print(f"  {len(results)} requests in {took:.0f} s: {len(ok)} ok (p50 {p50:.1f} s, max {max(lat or [0]):.1f} s), "
              f"{refusals[0]} retried no-capacity refusals, failed statuses {bad or 'none'}")
        c.check(len(results) == args.requests and len(ok) == args.requests,
                f"clients: every request answered 200 ({len(ok)}/{args.requests})")
        with open(work / "gateway.log", "rb") as f:
            f.seek(mark)
            lines = [ln for ln in f.read().decode("utf-8", "replace").splitlines() if DEPARTED.search(ln)]
        for ln in lines[:5]:
            print("  gateway: " + ln[-160:])
        c.check(not lines, f"gateway: no busy node was taken for gone ({len(lines)} false departure line(s))")
        c.check(samples > 0 and offline == 0, f"gateway: both nodes online at every sample ({samples} samples, {offline} offline)")
        if args.guard:
            glog = (work / "ollama-guard.log").read_text("utf-8", "replace").splitlines()
            refused = [ln for ln in glog if " refused " in ln]
            print(f"  ollama-guard: {len(refused)} refused request(s) during the run "
                  f"({sum(' 429' in ln for ln in refused)} with 429)")
            c.check(not refused, f"ollama-guard: refused nothing ({len(refused)} refusal(s))")
        print(f"busy-heartbeat-e2e ({args.node} nodes, {args.model}): {c.passed} passed, {c.failed} failed")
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
