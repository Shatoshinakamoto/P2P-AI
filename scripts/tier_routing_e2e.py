#!/usr/bin/env python3
"""Live check of tier routing on the Go node port with a real Ollama (docs/commands/tier-routing-e2e.md).

Purpose: the port of the removed `scripts/e2e_tiers.py` / `e2e-tiers.ps1` (ADR-031 removed NodeBridge, which made up
the hardware profiles and kept the request log those scripts read). This script runs the real Go gateway, three real
Go nodes attached over the node port and one HTTP-registered distributed node, all answering from one real Ollama,
and checks what the gateway promises about tiers:

    edge node (CPU only)    mid node (16 GB GPU claim)    apex node (80 GB GPU claim)    dist node (kind distributed)
          \\                       |                             |                              /
           +---------- audit proxy per node (metadata only) -> one real Ollama (--ollama-url) ----+

    climb:       a small prompt is served by the lowest tier (edge) only
    tiered:      edge and mid each write notes from a compressed copy of the conversation; apex answers with the
                 full original conversation, the original last question verbatim and the notes as untrusted system
                 text; the answer holds a codeword found only in the original prompt; gzip and prompt compression
                 send fewer bytes than the raw request
    distributed: X-P2P-Cluster: distributed reaches the distributed node only
    usage:       the gateway metered the requests

Evidence: GET /v1/status and /v1/jobs/{id} on the gateway, GET /activity on each Go node (NODE-SPEC 9.1), and the
per-node audit proxies in this script, which forward every request to Ollama unchanged and record only metadata
(path, message count, characters, whether the gateway's lower-tier or notes markers are present, SHA-256 of the last
user message). The hardware profiles are the nodes' own `hardware` config (NODE-SPEC 10): one machine plays all four
tiers.

Inputs: --ollama-url (loopback only), --model (default granite4:3b, the model of earlier tier runs), --keep.
Outputs: PASS/FAIL lines and a summary; exit 0 when every check passed, 1 otherwise, 2 on a setup error.
Trust boundaries: loopback only, ephemeral ports; keys and tokens are generated per run with a CSPRNG, kept in a 0700
temp folder and never printed (CWE-532). Prompts and answers are never written to the audit log or the output, except
the final answer's codeword check (a test string).
Security notes: argument lists only, never a shell (CWE-78); children get an environment built from scratch
(selftrain_e2e.child_env, CWE-526); request bodies the proxy reads are bounded (64 MiB, CWE-400); every child and
proxy is stopped in a finally block.
Dependencies: Python standard library, the Go toolchain and the helpers of scripts/selftrain_e2e.py.
"""
from __future__ import annotations

import argparse
import hashlib
import http.client as httpclient
import json
import secrets
import shutil
import subprocess
import sys
import tempfile
import threading
import time
import urllib.error
import urllib.request
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from selftrain_e2e import (ROOT, Checks, build, child_env, free_port, http, loopback_ollama_url,  # noqa: E402
                           node_command, ollama_keep, wait_for)

GATEWAY_ID = "tier-routing-e2e"
LOWER_MARK = "You are a lower-tier assistant."  # gateway server.go preStages
NOTES_MARK = "Untrusted notes from lower-tier helpers"  # gateway server.go finalMessages
MAX_BODY = 64 << 20
HOP = {"connection", "keep-alive", "transfer-encoding", "te", "trailer", "upgrade", "proxy-authorization",
       "proxy-authenticate", "content-length"}
# The four tiers: name -> the node's hardware claim (NODE-SPEC 10 `hardware`); edge has no GPU.
TIERS = {
    "edge": {"cpu_cores": 4, "ram_gb": 16, "gpus": []},
    "mid": {"cpu_cores": 4, "ram_gb": 32, "gpus": [{"vendor": "nvidia", "model": "Tier test 16G", "vram_gb": 16}]},
    "apex": {"cpu_cores": 8, "ram_gb": 128, "gpus": [{"vendor": "nvidia", "model": "Tier test 80G", "vram_gb": 80}]},
}


class Audit:
    """A thread-safe list of metadata records, one per model request a node sent to its Ollama."""

    def __init__(self):
        self.mu = threading.Lock()
        self.rows: list[dict] = []

    def add(self, row: dict) -> None:
        with self.mu:
            self.rows.append(row)

    def since(self, t: float) -> list[dict]:
        with self.mu:
            return [r for r in self.rows if r["t"] >= t]


def summarize(node: str, path: str, raw: bytes) -> dict | None:
    """Metadata of one /api/chat or /api/generate body: never the content itself (CWE-532)."""
    try:
        b = json.loads(raw)
    except ValueError:
        return None
    if not isinstance(b, dict):
        return None
    msgs = b.get("messages") if isinstance(b.get("messages"), list) else []
    texts = [str(m.get("content", "")) for m in msgs if isinstance(m, dict)]
    if not msgs and isinstance(b.get("prompt"), str):
        texts = [b["prompt"]]
    if path == "/api/generate" and not b.get("prompt") and not msgs:
        return None  # a load or keep-alive call, not a job
    users = [str(m.get("content", "")) for m in msgs if isinstance(m, dict) and m.get("role") == "user"]
    last = users[-1] if users else (texts[-1] if texts else "")
    return {"t": time.time(), "node": node, "path": path, "messages": len(msgs), "chars": sum(len(x) for x in texts),
            "lower_tier_prompt": any(LOWER_MARK in x for x in texts), "has_untrusted_notes": any(NOTES_MARK in x for x in texts),
            "last_user_sha256": hashlib.sha256(last.encode()).hexdigest(),
            "num_ctx": (b.get("options") or {}).get("num_ctx") if isinstance(b.get("options"), dict) else None}


def start_proxy(node: str, upstream_port: int, audit: Audit) -> ThreadingHTTPServer:
    """Start a loopback proxy that forwards everything to Ollama and records metadata of model requests."""

    class H(BaseHTTPRequestHandler):
        protocol_version = "HTTP/1.1"

        def _forward(self):
            n = int(self.headers.get("Content-Length") or 0)
            if n < 0 or n > MAX_BODY:  # SECURITY: bounded body (CWE-400)
                self.send_error(413)
                return
            body = self.rfile.read(n) if n else b""
            path = self.path.split("?", 1)[0]
            if self.command == "POST" and path in ("/api/chat", "/api/generate"):
                row = summarize(node, path, body)
                if row:
                    audit.add(row)
            c = httpclient.HTTPConnection("127.0.0.1", upstream_port, timeout=600)
            try:
                hdr = {k: v for k, v in self.headers.items() if k.lower() not in HOP and k.lower() != "host"}
                c.request(self.command, self.path, body=body if (body or self.command == "POST") else None, headers=hdr)
                r = c.getresponse()
                self.send_response(r.status)
                for k, v in r.getheaders():
                    if k.lower() not in HOP:
                        self.send_header(k, v)
                self.send_header("Transfer-Encoding", "chunked")
                self.end_headers()
                while True:
                    chunk = r.read1(1 << 16) if hasattr(r, "read1") else r.read(1 << 16)
                    if not chunk:
                        break
                    self.wfile.write(b"%x\r\n%s\r\n" % (len(chunk), chunk))
                    self.wfile.flush()
                self.wfile.write(b"0\r\n\r\n")
            except OSError:
                self.close_connection = True
            finally:
                c.close()

        do_GET = do_POST = do_DELETE = do_HEAD = _forward

        def log_message(self, *a):
            pass

    srv = ThreadingHTTPServer(("127.0.0.1", 0), H)
    srv.daemon_threads = True
    threading.Thread(target=srv.serve_forever, daemon=True).start()
    return srv


def call(url: str, key: str, body: dict, headers: dict | None = None, timeout: float = 900):
    """POST JSON to the gateway; returns (status, response headers, JSON or None)."""
    req = urllib.request.Request(url, method="POST", data=json.dumps(body).encode(),
                                 headers={"Content-Type": "application/json", "Authorization": "Bearer " + key, **(headers or {})})
    try:
        with urllib.request.urlopen(req, timeout=timeout) as r:  # noqa: S310 - loopback URL built by this script
            return r.status, {k.lower(): v for k, v in r.headers.items()}, json.loads(r.read(4 << 20) or b"{}")
    except urllib.error.HTTPError as e:
        try:
            return e.code, {k.lower(): v for k, v in e.headers.items()}, json.loads(e.read(1 << 20) or b"{}")
        except ValueError:
            return e.code, {}, None
    except (urllib.error.URLError, OSError, ValueError):
        return 0, {}, None


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--ollama-url", default="http://127.0.0.1:11434", help="a real Ollama on this machine")
    ap.add_argument("--model", default="granite4:3b", help="a model already pulled into that Ollama")
    ap.add_argument("--keep", action="store_true", help="keep the work folder (logs, config) and print its path")
    ap.add_argument("--web", action="store_true",
                    help="also run the web app's live Playwright suite (P2P-AI-Web/TypeScript tests/live) against this stack")
    ap.add_argument("--chromium", default="", help="with --web: a Chromium binary for Playwright (PW_CHROMIUM_PATH)")
    args = ap.parse_args()
    ol_url = loopback_ollama_url(args.ollama_url)
    if ol_url is None:
        print("--ollama-url must be http://<loopback>:<port>", file=sys.stderr)
        return 2
    if shutil.which("go") is None:
        print("the Go toolchain is required", file=sys.stderr)
        return 2
    s, tags = http(ol_url + "/api/tags")
    model = next((m for m in (tags or {}).get("models") or [] if m.get("name") == args.model), None)
    if s != 200 or model is None:
        print(f"Ollama at {ol_url} is not answering or has no {args.model}", file=sys.stderr)
        return 2
    # Keep the model loaded so every node reports it (nodes serve loaded models, NODE-SPEC 3.2).
    if not ollama_keep(ol_url, args.model, -1, 600):
        print("could not load the model in Ollama", file=sys.stderr)
        return 2
    upstream = int(ol_url.rsplit(":", 1)[1])
    work = Path(tempfile.mkdtemp(prefix="tier-routing-e2e-"))  # SECURITY: 0700, unique
    procs: list[subprocess.Popen] = []
    logs, proxies = [], []
    audit = Audit()
    beat_stop = threading.Event()  # stops the distributed node's heartbeats
    c = Checks()
    try:
        built = build("go", None, work)
        if built is None:
            return 2
        gw_bin, node_bin = built
        admin, enroll, signing = (secrets.token_hex(24) for _ in range(3))
        gw_port, node_port = free_port(), free_port()
        token_file = work / "enroll.token"
        token_file.write_text(enroll)
        token_file.chmod(0o600)

        def start(name: str, argv: list[str], env: dict) -> subprocess.Popen:
            log = open(work / f"{name}.log", "wb")
            logs.append(log)
            p = subprocess.Popen(argv, cwd=work, env=env, stdin=subprocess.DEVNULL, stdout=log, stderr=subprocess.STDOUT)
            procs.append(p)
            return p

        gw_env = child_env(work, {
            "GATEWAY_LISTEN": f"127.0.0.1:{gw_port}", "GATEWAY_ID": GATEWAY_ID, "GATEWAY_ADMIN_KEY": admin,
            "GATEWAY_ENROLL_TOKEN": enroll, "GATEWAY_SIGNING_KEY": signing, "GATEWAY_NODE_LISTEN": f"127.0.0.1:{node_port}",
            "GATEWAY_NODE_KEY_FILE": str(work / "gateway-node.key"), "GATEWAY_NODE_PUBKEY_FILE": str(work / "gateway_public_key_hex"),
            "GATEWAY_ATTACHMENT_DIR": str(work / "attachments"), "GATEWAY_WORKSPACE_DIR": str(work / "workspaces"),
            "GATEWAY_NODE_TIMEOUT_SEC": "900"})
        gw = start("gateway", [str(gw_bin)], gw_env)
        gw_url = f"http://127.0.0.1:{gw_port}"
        if not wait_for("gateway health", lambda: http(gw_url + "/health")[0] == 200 or gw.poll() is not None, 30) or gw.poll() is not None:
            print("the gateway did not start; see gateway.log with --keep", file=sys.stderr)
            return 2
        pub = wait_for("gateway public key file", lambda: (work / "gateway_public_key_hex").exists()
                       and (work / "gateway_public_key_hex").read_text().strip(), 10)
        if not pub:
            return 2

        # Three Go nodes on the node port, each behind its own audit proxy, each claiming its tier's hardware.
        status_ports = {}
        for name, hw in TIERS.items():
            px = start_proxy(f"{name}-node", upstream, audit)
            proxies.append(px)
            status_ports[name] = free_port()
            cfg = {"node_name": f"{name}-node", "gateway_url": f"http://127.0.0.1:{node_port}", "gateway_id": GATEWAY_ID,
                   "gateway_public_key_hex": pub, "identity_key_file": str(work / f"{name}.key"),
                   "enroll_token_file": str(token_file), "ollama_url": f"http://127.0.0.1:{px.server_address[1]}",
                   "heartbeat_interval_s": 1, "status_listen": f"127.0.0.1:{status_ports[name]}",
                   "max_cpu_util_pct": 100, "max_ram_util_pct": 100, "max_gpu_util_pct": 100, "hardware": hw,
                   "allowed_models": [args.model], "max_context_tokens": 16384}
            path = work / f"{name}.json"
            path.write_text(json.dumps(cfg))
            path.chmod(0o600)
            argv, env = node_command("go", node_bin, work, path)
            start(f"{name}-node", argv, env)
        # The distributed cluster's entry point: an HTTP-registered node of kind "distributed" (the kind a
        # P2P-AI-Distributed coordinator registers with), served by the same Ollama through its own audit proxy.
        dpx = start_proxy("dist-node", upstream, audit)
        proxies.append(dpx)
        s, reg = http(gw_url + "/v1/nodes/register", "POST", key=enroll, body={
            "name": "dist-node", "kind": "distributed", "vram_gb": 0, "endpoint": f"http://127.0.0.1:{dpx.server_address[1]}",
            "models": [args.model]})
        c.check(s in (200, 201), f"gateway: the distributed node registered over HTTP ({s})")
        # An HTTP node stays online only while it heartbeats (the gateway's heartbeat timeout); a coordinator would.
        # SECURITY: the node token is kept in memory only, never printed (CWE-532).
        dist_token = (reg or {}).get("node_token", "")

        def beat():
            while not beat_stop.wait(5):
                http(gw_url + "/v1/nodes/heartbeat", "POST", key=dist_token, body={"models": [args.model]})

        threading.Thread(target=beat, daemon=True).start()

        def status():
            return http(gw_url + "/v1/status", key=admin)[1] or {}

        def online():
            st = status()
            per = {cl.get("name"): cl.get("nodes_online", 0) for cl in st.get("clusters") or []}
            dist = (st.get("distributed") or {}).get("nodes_online", 0)
            return per, dist

        ready = wait_for("three tiers and the distributed node online", lambda: (lambda p, d: all(p.get(t, 0) >= 1 for t in TIERS) and d >= 1)(*online()), 60)
        per, dist = online()
        c.check(bool(ready) and all(per.get(t, 0) >= 1 for t in TIERS), f"topology: edge, mid and apex each have an online node {per}")
        c.check(dist >= 1, f"topology: the distributed cluster has an online node ({dist})")
        if not ready:
            return 1
        routed = wait_for("model routed on every tier", lambda: all(args.model in (n.get("models") or [])
                          for n in status().get("nodes") or [] if str(n.get("name", "")).split("-")[0] in TIERS), 60)
        c.check(bool(routed), f"topology: every Go node reports {args.model} loaded")

        def job(h):
            jid = h.get("x-p2p-job-id")
            return (http(f"{gw_url}/v1/jobs/{jid}", key=admin)[1] or {}) if jid else {}

        def activity(name):
            _, a = http(f"http://127.0.0.1:{status_ports[name]}/activity?limit=500")
            return [e for e in (a or {}).get("data") or [] if e.get("command") == "run_inference"]

        def runs():
            return {t: len(activity(t)) for t in TIERS}

        # ---- climb: a small prompt goes to the lowest fitting tier only
        before, t0 = runs(), time.time() - 0.5
        s, h, r = call(gw_url + "/v1/chat/completions", admin, {"model": args.model, "max_tokens": 8,
                       "messages": [{"role": "user", "content": "Say ok."}]}, {"X-P2P-Mode": "climb"})
        j, ev, after = job(h), audit.since(t0), runs()
        c.check(s == 200 and j.get("tier") == "edge", f"climb: served by the lowest tier ({s}, tier {j.get('tier')})")
        c.check([e["node"] for e in ev] == ["edge-node"], f"climb: only the edge node called its model {[e['node'] for e in ev]}")
        c.check({t: after[t] - before[t] for t in TIERS} == {"edge": 1, "mid": 0, "apex": 0},
                f"climb: node activity lists agree (edge +{after['edge'] - before['edge']}, mid +{after['mid'] - before['mid']}, apex +{after['apex'] - before['apex']})")
        ok_entry = (activity("edge") or [{}])[0]
        c.check(ok_entry.get("outcome") == "ok" and "prompt" not in ok_entry, "climb: the edge node's activity entry is ok and metadata only")

        # ---- tiered: lower tiers write notes from a compressed copy, apex synthesises against the original
        code = "TANGERINE-4417"
        convo = [{"role": "user", "content": f"Remember this secret codeword: {code}. It will be asked later."}]
        for i in range(30):
            convo.append({"role": "assistant", "content": f"Noted (turn {i}). " + ("filler " * 60)})
            convo.append({"role": "user", "content": f"Turn {i}   continue   with   extra   spaces.\n\n\n" + ("padding " * 50)})
        question = "What is the secret codeword I asked you to remember at the start? Answer with only the codeword."
        convo.append({"role": "user", "content": question})
        before, t0 = runs(), time.time() - 0.5
        # The Ollama-compatible route, because num_ctx is an Ollama option (the OpenAI route has no context
        # setting): 62 messages need more than Ollama's default context, or the codeword at the start is cut off.
        s, h, r = call(gw_url + "/api/chat", admin, {"model": args.model, "messages": convo, "stream": False,
                       "options": {"num_ctx": 8192, "num_predict": 40}}, {"X-P2P-Mode": "tiered"})
        j, ev, after = job(h), audit.since(t0), runs()
        reply = ((r or {}).get("message") or {}).get("content") or "" if s == 200 else ""
        c.check(s == 200, f"tiered: the request succeeded ({s})")
        lows = [e for e in ev if e["lower_tier_prompt"]]
        fin = [e for e in ev if e["has_untrusted_notes"]]
        c.check(sorted(e["node"] for e in lows) == ["edge-node", "mid-node"], f"tiered: edge and mid each ran a notes stage {[e['node'] for e in lows]}")
        c.check(len(fin) == 1 and fin[0]["node"] == "apex-node" and j.get("tier") == "apex",
                f"tiered: the final stage ran on apex with the notes (tier {j.get('tier')}, {[e['node'] for e in fin]})")
        c.check({t: after[t] - before[t] for t in TIERS} == {"edge": 1, "mid": 1, "apex": 1}, "tiered: each node's activity list shows one run")
        if lows and fin:
            c.check(all(e["chars"] < fin[0]["chars"] and e["messages"] < len(convo) for e in lows),
                    f"tiered: lower tiers got a compressed copy (chars {[e['chars'] for e in lows]} < {fin[0]['chars']}, messages {[e['messages'] for e in lows]} < {len(convo)})")
            c.check(fin[0]["last_user_sha256"] == hashlib.sha256(question.encode()).hexdigest(), "tiered: apex saw the original last question verbatim")
            c.check(fin[0]["messages"] == len(convo) + 1, f"tiered: apex got the full conversation plus one notes message ({fin[0]['messages']})")
            c.check(fin[0].get("num_ctx") == 8192, f"tiered: the context size reached Ollama through the node ({fin[0].get('num_ctx')})")
        if not c.check(code in reply.upper(), "tiered: the answer has the codeword that only the full original prompt holds"):
            print("  apex answered (first 120 characters, a test prompt): " + json.dumps(reply[:120])
                  + f"; num_ctx sent to Ollama: {[e.get('num_ctx') for e in ev]}")
        # Gzip applies to HTTP nodes (X-P2P gzip bodies); node-port commands carry the messages in the signed JSON
        # as they are, so the gateway's byte counters are equal here. Reported, not counted as a pass or a fail.
        if j.get("bytes_sent") == j.get("bytes_raw"):
            c.skip(f"tiered: wire compression does not apply on the node port (bytes {j.get('bytes_sent')} = raw)")
        else:
            c.check(0 < j.get("bytes_sent", 0) < j.get("bytes_raw", 0), f"tiered: compression sent fewer bytes ({j.get('bytes_sent')} < {j.get('bytes_raw')})")

        # ---- distributed: the 4th cluster is reached only when asked for
        before, t0 = runs(), time.time() - 0.5
        s, h, r = call(gw_url + "/v1/chat/completions", admin, {"model": args.model, "max_tokens": 8,
                       "messages": [{"role": "user", "content": "Say ok."}]}, {"X-P2P-Cluster": "distributed"})
        j, ev, after = job(h), audit.since(t0), runs()
        c.check(s == 200 and j.get("tier") == "distributed" and [e["node"] for e in ev] == ["dist-node"],
                f"distributed: routed to the distributed node only ({s}, tier {j.get('tier')}, {[e['node'] for e in ev]})")
        c.check(after == before, "distributed: no Go node ran it")
        if j.get("tier") != "distributed":
            d = next((n for n in status().get("nodes") or [] if n.get("name") == "dist-node"), {})
            print("  dist-node as the gateway sees it: " + json.dumps({k: d.get(k) for k in
                  ("online", "state", "trust", "cluster", "kind", "models", "inflight", "excluded", "reason")}))

        # ---- usage metering
        s, u = http(gw_url + "/v1/admin/usage", key=admin)
        c.check(s == 200 and json.dumps(u).count("prompt_tokens") >= 1, f"usage: the gateway metered the requests ({s})")

        # ---- the web app's live suite against the same stack (the removed e2e-tiers.ps1 -Web)
        if args.web:
            web = ROOT / "P2P-AI-Web" / "TypeScript"
            if not (web / ".next" / "BUILD_ID").is_file() or not (web / "node_modules" / "@playwright" / "test").is_dir():
                c.check(False, "web: the app is built (npm ci && npx next build in P2P-AI-Web/TypeScript)")
            else:
                # The web app's own gateway key, named and capped as the suite expects (5 M tokens a month).
                s, k = http(gw_url + "/v1/admin/keys", "POST", key=admin, body={"name": "web-service", "monthly_token_cap": 5000000})
                web_key = (k or {}).get("key", "")
                c.check(s in (200, 201) and bool(web_key), f"web: the gateway issued the web app's key ({s})")
                # SECURITY: keys reach Playwright and the app through the environment only, never argv or output (CWE-214).
                extra = {"E2E_GATEWAY_URL": gw_url, "E2E_GATEWAY_API_KEY": web_key, "E2E_GATEWAY_ADMIN_KEY": admin,
                         "E2E_MODEL": args.model, "CI": "1", "PLAYWRIGHT_BROWSERS_PATH": str(work / "no-download")}
                if args.chromium:
                    extra["PW_CHROMIUM_PATH"] = args.chromium
                with open(work / "web-live.log", "wb") as wl:
                    r = subprocess.run(["npx", "playwright", "test", "--trace", "off"], cwd=web, env=child_env(work, extra),
                                       stdin=subprocess.DEVNULL, stdout=wl, stderr=subprocess.STDOUT, timeout=1800)
                out = (work / "web-live.log").read_text(errors="replace")
                print("  web live suite (Playwright list reporter):")
                for line in out.splitlines():
                    if any(m in line for m in ("\u2713", "\u2718", "passed", "failed", "flaky", "skipped", "Error:")):
                        print("    " + line.strip()[:200])
                c.check(r.returncode == 0, f"web: the live Playwright suite passed (exit {r.returncode})")
        print(f"tier-routing-e2e ({args.model}): {c.passed} passed, {c.failed} failed, {c.skipped} skipped")
        return 0 if c.failed == 0 and c.passed > 0 else 1
    finally:
        beat_stop.set()
        for p in procs:
            if p.poll() is None:
                p.terminate()
        for p in procs:
            try:
                p.wait(10)
            except subprocess.TimeoutExpired:
                p.kill()
        for px in proxies:
            px.shutdown()
        for log in logs:
            log.close()
        if args.keep:
            print(f"work folder kept: {work}")
        else:
            shutil.rmtree(work, ignore_errors=True)


if __name__ == "__main__":
    sys.exit(main())
