"""Negative-path smoke test (TEST ONLY) for deploy/compose.yml + deploy/compose.negative.yml, stdlib + p2pnode.

Run by scripts/p2p.py docker-negative (docs/commands/p2p-docker-negative.md). Three parts:
  node side     the node under test is attached to the rogue gateway (deploy/rogue_gateway.py), not the
                real one. Its report must show that the node stopped at a hello from another gateway id,
                refused every forged or disallowed command with the expected code, still served both
                control jobs, and that only those two reached its Ollama (the mock's generation count).
  gateway side  this smoke acts as a rogue node against the real gateway's node port: no or a wrong
                enrollment token, a peer id that does not match the key, an auth signed by another key,
                a replayed auth and a made-up session token must all be refused.
  stale node    a node that attached and then stopped polling must not leave a user waiting for long:
                its job fails with 5xx within the heartbeat timeout, it is then shown offline, and the
                next request fails at once. A model no node offers is refused.
Exit 0 only if every check passes. Secrets are never printed.

Env: SMOKE_GATEWAY and GATEWAY_ADMIN_KEY as for deploy/smoke.py (its helpers are reused), SMOKE_ENROLL_TOKEN
(the gateway's enrollment token), SMOKE_NODE_PORT_URL (the real gateway's node port, default
http://gateway:8090), SMOKE_ROGUE_URL (default http://rogue-gateway:8090), SMOKE_MOCK_OLLAMA_URL (the node's
mock Ollama), SMOKE_MODEL (the node's model), SMOKE_STALE_WAIT_S (default 45, 10-300: how long a job on
the stale node may take to fail).

Security: a test client for a private compose network. URLs are validated as http(s) without user info
(CWE-20); the admin key and the enrollment token are sent only as bearer headers and never printed
(CWE-532); every response read is bounded (CWE-400). Its own node keys are random per run.
"""
import json
import os
import secrets
import sys
import time
import urllib.error
import urllib.request

import smoke
from p2pnode import crypto
from smoke import ADMIN, call, check, js, pace

ENROLL = os.environ.get("SMOKE_ENROLL_TOKEN", "")
NODE_PORT = smoke._http_url("SMOKE_NODE_PORT_URL", os.environ.get("SMOKE_NODE_PORT_URL", "http://gateway:8090"))
ROGUE = smoke._http_url("SMOKE_ROGUE_URL", os.environ.get("SMOKE_ROGUE_URL", "http://rogue-gateway:8090"))
MOCK = smoke.MOCK_OLLAMA_URL
MODEL = smoke.MODEL
STALE_MODEL = "stale-model:1b"
UNKNOWN_MODEL = "no-such-model:1b"
REPORT_WAIT_S = 240
MAX_READ = 1 << 20
_stale_text = os.environ.get("SMOKE_STALE_WAIT_S", "45")
if not _stale_text.isdigit() or not 10 <= int(_stale_text) <= 300:
    print("SMOKE_STALE_WAIT_S must be 10-300", file=sys.stderr)
    sys.exit(2)
STALE_WAIT_S = int(_stale_text)


def post(base, path, body, bearer=None):
    """POST JSON to base+path; return (status, decoded JSON or {}). Reads at most MAX_READ bytes."""
    h = {"Content-Type": "application/json"}
    if bearer:
        h["Authorization"] = "Bearer " + bearer  # SECURITY: header only, never logged
    req = urllib.request.Request(base + path, method="POST", headers=h, data=json.dumps(body).encode())
    try:
        with urllib.request.urlopen(req, timeout=60) as r:
            return r.status, js(r.read(MAX_READ))
    except urllib.error.HTTPError as e:
        return e.code, js(e.read(MAX_READ))


def get_json(url):
    try:
        with urllib.request.urlopen(url, timeout=10) as r:
            return js(r.read(MAX_READ))
    except (OSError, urllib.error.URLError):
        return {}


def hello(ident, token, peer_id=None):
    cn = secrets.token_bytes(32)
    s, b = post(NODE_PORT, "/v1/node/hello", {
        "protocol_version": 1, "client_nonce_hex": cn.hex(),
        "identity": {"peer_id": peer_id or ident.peer_id, "public_key_hex": ident.public_key.hex(),
                     "key_algorithm": "ed25519"}}, token)
    return s, b, cn


def auth_body(signer, peer_id, cn, b):
    sn = bytes.fromhex(b.get("server_nonce_hex", "00" * 32))
    sig = signer.sign(crypto.auth_bytes(cn, sn, str(b.get("gateway_id", ""))))
    return {"peer_id": peer_id, "signature_hex": sig.hex()}


def node_side():
    r = {}
    for _ in range(REPORT_WAIT_S):
        r = get_json(ROGUE + "/rogue/report")
        if r.get("done"):
            break
        time.sleep(1)
    check("rogue gateway finished its scenarios", r.get("done") is True, r)
    check("node does not go on to /auth after a hello from another gateway id",
          r.get("hellos", 0) >= 2 and r.get("auth_after_impostor") == 0, (r.get("hellos"), r.get("auth_after_impostor")))
    check("node attaches to the gateway it trusts", r.get("attached") is True)
    for name in ("control-1", "control-2"):
        c = (r.get("controls") or {}).get(name) or {}
        check(f"node serves a valid signed job ({name})", c.get("completed") and c.get("text"), c)
    for s in r.get("scenarios") or []:
        check(f"node refuses {s.get('name')} ({s.get('expect')})",
              s.get("got") and s.get("ok") is False and s.get("message") == s.get("expect"), s)
    check("the node's rogue scenarios were all reported", len(r.get("scenarios") or []) == 14, len(r.get("scenarios") or []))
    if MOCK:
        g = (get_json(MOCK + "/mock/stats").get("generations") or {}).get(MODEL)
        check("only the two valid jobs reached the node's Ollama", g == 2, g)


def gateway_side():
    """Rogue-node checks against the real gateway's node port. Returns an attached (ident, token) or None."""
    me, other = crypto.Identity(os.urandom(32)), crypto.Identity(os.urandom(32))
    s, _, _ = hello(me, None)
    check("gateway refuses a hello without the enrollment token (401)", s == 401, s)
    s, _, _ = hello(me, "wrong-" + secrets.token_hex(8))
    check("gateway refuses a hello with a wrong enrollment token (401)", s == 401, s)
    s, _, _ = hello(me, ENROLL, peer_id="0" * 40)
    check("gateway refuses a peer id that is not the key's hash (400)", s == 400, s)
    s, b, cn = hello(me, ENROLL)
    s2, _ = post(NODE_PORT, "/v1/node/auth", auth_body(other, me.peer_id, cn, b))
    check("gateway refuses an auth signed by another key (401)", s == 200 and s2 == 401, (s, s2))
    s, b, cn = hello(me, ENROLL)
    body = auth_body(me, me.peer_id, cn, b)
    s2, a = post(NODE_PORT, "/v1/node/auth", body)
    s3, _ = post(NODE_PORT, "/v1/node/auth", body)
    token = a.get("session_token") or ""
    check("gateway accepts a correct auth once and refuses its replay (401)", s2 == 200 and token and s3 == 401, (s2, s3))
    s, _ = post(NODE_PORT, "/v1/node/capabilities", {"peer_id": me.peer_id}, secrets.token_hex(32))
    check("gateway refuses a made-up session token (401)", s == 401, s)
    return (me, token) if token else None


def stale_node(attached, key):
    me, token = attached
    digest = secrets.token_hex(32)
    caps = {"peer_id": me.peer_id, "node_name": "neg-stale", "cpu_cores": 4, "system_ram_bytes": 4 << 30,
            "devices": [{"index": 0, "vendor": "", "model": "cpu", "vram_total_bytes": 0, "vram_free_bytes": 0,
                         "backend": "cpu"}],
            "max_loaded_models": 1, "loaded": [{"digest": digest, "name": STALE_MODEL, "vram_bytes": 0}],
            "mode": "PUBLIC", "recommended_models": [], "models": [STALE_MODEL], "compression": ["gzip"]}
    s1, _ = post(NODE_PORT, "/v1/node/capabilities", caps, token)
    s2, _ = post(NODE_PORT, "/v1/node/heartbeat", {"status": {"cpu_util_pct": 0, "gpu_util_pct": 0, "temperature_c": 0,
                                                             "vram_free_bytes": 0, "loaded": caps["loaded"], "active_jobs": 0}}, token)
    s, raw = call("GET", "/v1/status", ADMIN)
    mine = [n for n in js(raw).get("nodes") or [] if str(n.get("name", "")).startswith("neg-stale-")]
    check("a test node that attached and polled once is listed online", s1 == 200 and s2 == 200
          and len(mine) == 1 and mine[0].get("online"), (s1, s2, mine))
    # From now on the test node never polls again: it has gone stale.
    pace()
    t0 = time.monotonic()
    s, _ = call("POST", "/v1/chat/completions", key,
                {"model": STALE_MODEL, "messages": [{"role": "user", "content": "hi"}], "stream": False})
    took = time.monotonic() - t0
    check(f"a job for the stale node fails with 5xx within {STALE_WAIT_S} s", 500 <= s < 600 and took <= STALE_WAIT_S,
          (s, round(took, 1)))
    print(f"INFO the stale node's job failed after {took:.1f} s", flush=True)
    for _ in range(STALE_WAIT_S):
        s, raw = call("GET", "/v1/status", ADMIN)
        mine = [n for n in js(raw).get("nodes") or [] if str(n.get("name", "")).startswith("neg-stale-")]
        if mine and not mine[0].get("online"):
            break
        time.sleep(1)
    check("the stale node is then shown offline", len(mine) == 1 and not mine[0].get("online"), mine)
    pace()
    t0 = time.monotonic()
    s, _ = call("POST", "/v1/chat/completions", key,
                {"model": STALE_MODEL, "messages": [{"role": "user", "content": "hi"}], "stream": False})
    took = time.monotonic() - t0
    check("the next request for its model gets 503 at once", s == 503 and took < 5, (s, round(took, 1)))
    pace()
    s, _ = call("POST", "/v1/chat/completions", key,
                {"model": UNKNOWN_MODEL, "messages": [{"role": "user", "content": "hi"}], "stream": False})
    check("a model no node offers is refused (4xx or 503, never 200)", s != 200 and (400 <= s < 500 or s == 503), s)


def main() -> int:
    if not ADMIN or not ENROLL:
        print("GATEWAY_ADMIN_KEY and SMOKE_ENROLL_TOKEN are required", file=sys.stderr)
        return 2
    print("negative smoke", flush=True)
    s, raw = call("GET", "/health")
    check("gateway health", s == 200, raw)
    node_side()
    attached = gateway_side()
    kid = ""
    try:
        s, raw = call("POST", "/v1/admin/keys", ADMIN, {"name": "smoke-negative", "monthly_token_cap": 100000})
        k = js(raw)
        uk, kid = k.get("key") or "", k.get("id") or ""
        check("admin creates user key", s in (200, 201) and uk and kid, s)
        if uk and attached:
            stale_node(attached, uk)
    finally:
        if kid:
            s, _ = call("DELETE", f"/v1/admin/keys/{kid}", ADMIN)
            check("smoke API key revoked", s == 200, s)
    print(f"{sum(smoke.results)}/{len(smoke.results)} checks passed")
    return 0 if all(smoke.results) else 1


if __name__ == "__main__":
    sys.exit(main())
