"""Smoke test for the compose stacks: gateway (built-in node attachment) + node + (mock) Ollama, stdlib only.

Env: SMOKE_GATEWAY (default http://gateway:8080), GATEWAY_ADMIN_KEY (required), SMOKE_MODEL (required),
SMOKE_NODE_NAME (the node's P2P_NODE_NAME; default docker-live-node, as in the root docker-compose.yml).
Exit 0 only if every check passes. Secrets are never printed.
"""
import json
import os
import sys
import time
import urllib.error
import urllib.request

G = os.environ.get("SMOKE_GATEWAY", "http://gateway:8080").rstrip("/")
ADMIN = os.environ.get("GATEWAY_ADMIN_KEY", "")
MODEL = os.environ.get("SMOKE_MODEL", "")
EXPECT_UNAVAILABLE = os.environ.get("SMOKE_EXPECT_UNAVAILABLE", "0") == "1"
EXPECT_NODE_OFFLINE = os.environ.get("SMOKE_EXPECT_NODE_OFFLINE", "0") == "1"


def call(method, path, key=None, body=None):
    h = {"Content-Type": "application/json"}
    if key:
        h["Authorization"] = "Bearer " + key
    req = urllib.request.Request(G + path, method=method, headers=h, data=None if body is None else json.dumps(body).encode())
    try:
        with urllib.request.urlopen(req, timeout=60) as r:
            return r.status, r.read()
    except urllib.error.HTTPError as e:
        return e.code, e.read()


def js(raw):
    try:
        return json.loads(raw)
    except ValueError:
        return {}


results = []


# SECURITY: allow-listed characters only, so the value cannot widen the name match below (CWE-20).
LIVE_NODE_NAME = os.environ.get("SMOKE_NODE_NAME", "docker-live-node")
if not LIVE_NODE_NAME or len(LIVE_NODE_NAME) > 64 or not all(
        c.isascii() and (c.isalnum() or c in "._-") for c in LIVE_NODE_NAME):
    print("SMOKE_NODE_NAME must be 1-64 characters of [A-Za-z0-9._-]", file=sys.stderr)
    sys.exit(2)


def is_live_node(node) -> bool:
    """True when a gateway node record is the P2P worker started by the compose stack.

    The gateway registers each attached node as ``<node_name>-<first 6 hex of peer id>``
    (node_attach.go, the same scheme NodeBridge used), so it never shows the bare node name.
    Matching the exact prefix plus a
    6-character hex suffix still rejects a static Ollama node or any other peer (fail closed).
    """
    name = str(node.get("name", ""))
    prefix = LIVE_NODE_NAME + "-"
    suffix = name[len(prefix):]
    return name.startswith(prefix) and len(suffix) == 6 and all(c in "0123456789abcdef" for c in suffix)


def check(name, ok, detail=""):
    results.append(bool(ok))
    print(("PASS " if ok else "FAIL ") + name + ((" :: " + str(detail)[:160]) if not ok and detail else ""), flush=True)


def main() -> int:
    if not ADMIN or not MODEL:
        print("GATEWAY_ADMIN_KEY and SMOKE_MODEL are required", file=sys.stderr)
        return 2
    s, raw = call("GET", "/health")
    check("gateway health", s == 200, raw)
    nodes = []
    online = []
    if EXPECT_NODE_OFFLINE:
        for _ in range(60):
            s, raw = call("GET", "/v1/status", ADMIN)
            nodes = js(raw).get("nodes", [])
            online = [n for n in nodes if n.get("online")]
            if not online:
                break
            time.sleep(1)
        check("no online P2P node remains after worker stop (no static fallback peer)",
              not online and all(is_live_node(n) for n in nodes), raw)
    elif EXPECT_UNAVAILABLE:
        s, raw = call("GET", "/v1/status", ADMIN)
        nodes = js(raw).get("nodes", [])
        online = [n for n in nodes if n.get("online")]
        check("only the expected P2P peer is registered during provider outage (no static Ollama peer)",
              len(nodes) <= 1 and all(is_live_node(n) for n in nodes), raw)
    else:
        for _ in range(60):
            s, raw = call("GET", "/v1/status", ADMIN)
            nodes = js(raw).get("nodes", [])
            online = [n for n in nodes if n.get("online")]
            # Exactly one node is expected: the P2P worker attached to the gateway's node port.
            # A static Ollama fallback or any extra peer is a test failure.
            if len(nodes) == 1 and len(online) == 1 and is_live_node(online[0]):
                break
            time.sleep(1)
        check("exactly one online P2P node attached to the gateway (no static Ollama node)",
              len(nodes) == 1 and len(online) == 1 and is_live_node(online[0]), raw)
        advertised_models = online[0].get("models", []) if online else []
        check("provider node advertises selected model", MODEL in advertised_models, advertised_models)
    body = {"model": MODEL, "messages": [{"role": "user", "content": "hi"}], "stream": False}
    s, _ = call("POST", "/v1/chat/completions", None, body)
    check("request without key rejected (401)", s == 401, s)
    s, _ = call("GET", "/v1/status", "x" * 32)
    check("wrong admin key rejected", s in (401, 403), s)
    uk = ""
    kid = ""
    try:
        s, raw = call("POST", "/v1/admin/keys", ADMIN, {"name": "smoke", "monthly_token_cap": 100000})
        k = js(raw)
        uk = k.get("key") or k.get("secret") or k.get("api_key") or ""
        kid = k.get("id") or k.get("key_id") or ""
        check("admin creates user key", s in (200, 201) and uk and kid, s)
        if uk:
            s, raw = call("POST", "/v1/chat/completions", uk, body)
            if EXPECT_UNAVAILABLE:
                check("inference fails closed while provider is unavailable (no direct Ollama fallback)",
                      500 <= s < 600, s)
            else:
                txt = ((js(raw).get("choices") or [{}])[0].get("message") or {}).get("content", "")
                check("non-empty completion routed gateway->node->ollama", s == 200 and bool(txt.strip()), (s, raw))
    finally:
        if kid:
            s, raw = call("DELETE", f"/v1/admin/keys/{kid}", ADMIN)
            check("smoke API key revoked", s == 200, s)
            s, _ = call("GET", "/v1/usage", uk)
            check("revoked smoke key rejected", s == 401, s)
    print(f"{sum(results)}/{len(results)} checks passed")
    return 0 if all(results) else 1


if __name__ == "__main__":
    sys.exit(main())
