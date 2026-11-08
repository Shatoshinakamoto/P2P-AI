"""Smoke test for the compose stacks: gateway (built-in node attachment) + node + (mock) Ollama, stdlib only.

Env: SMOKE_GATEWAY (default http://gateway:8080), GATEWAY_ADMIN_KEY (required), SMOKE_MODEL (required),
SMOKE_NODE_NAME (the node's P2P_NODE_NAME; default docker-live-node, as in the root docker-compose.yml),
SMOKE_NODE_APPROVAL ("true" or "1" when the gateway runs with GATEWAY_NODE_REQUIRE_APPROVAL=true: the
smoke then checks that the new node gets no work, approves it with small hardware limits, checks that the
gateway believes only those limits, and revokes the approval at the end).
With the node routed it also checks the catalog and API routes (api_route_checks): /v1/models, /api/ps,
/api/show, /v1/completions, /v1/embeddings, /api/pull refused for a user key, and a model-limited key.
Exit 0 only if every check passes. Secrets are never printed.

Security: this is a test client. It talks only to the gateway named in SMOKE_GATEWAY, sends the admin key
only as a bearer header, and validates SMOKE_NODE_NAME before using it in a match (CWE-20).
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
NODE_APPROVAL = os.environ.get("SMOKE_NODE_APPROVAL", "0").strip().lower() in ("1", "true")
# Limits the approval mode grants. They are below what any test host reports for RAM and cores, so
# the check can see the gateway cap the claim, and RAM x 0.8 still fits a 1b model (1.6 GB estimate).
APPROVE_RAM_GB = 3
APPROVE_CPU_CORES = 1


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


def attached_live_node(want_caps=True):
    """Wait up to 60 s for exactly one attached node from this stack; return (doc, node) or (doc, None).

    Reads GET /v1/admin/nodes/attached (admin only), which lists every node connected to the
    gateway's node port, routed or not, with the hardware it claims. want_caps waits until the
    node has sent its capabilities, because the claim is empty before that.
    """
    doc = {}
    for _ in range(60):
        s, raw = call("GET", "/v1/admin/nodes/attached", ADMIN)
        doc = js(raw)
        nodes = doc.get("nodes", []) if s == 200 else []
        if len(nodes) == 1 and is_live_node({"name": nodes[0].get("node_name", "")}) and (
                nodes[0].get("capabilities_received") or not want_caps):
            return doc, nodes[0]
        time.sleep(1)
    return doc, None


def check(name, ok, detail=""):
    results.append(bool(ok))
    print(("PASS " if ok else "FAIL ") + name + ((" :: " + str(detail)[:160]) if not ok and detail else ""), flush=True)


def check_platform(uk, body):
    """Capability record v1 (docs/platform-roadmap.md phase 2): the node image probes its
    toolchains, the gateway lists the record and routes requests that carry requirements.
    Security checks: unmet requirements are refused (503), never sent to an arbitrary peer, and an
    unknown requirements key is refused (400, strict schema, CWE-20)."""
    s, raw = call("GET", "/v1/peers/capabilities", uk)
    if s == 404:
        # Only the Go gateway has capability records so far (MASTER-TODO section 11).
        print("SKIP peer capability checks: this gateway has no /v1/peers/capabilities")
        return
    data = js(raw).get("data") or []
    plat = (data[0].get("platform") if data else None) or {}
    check("peer capability listing shows the node's platform record",
          s == 200 and len(data) == 1 and plat.get("capabilities_version") == 1
          and (plat.get("os") or {}).get("family") == "linux" and plat.get("verification") == "self_reported", raw)
    s, raw = call("POST", "/v1/chat/completions", uk, dict(body, requirements={"os": "linux"}))
    check("request with met requirements is routed (200)", s == 200, (s, raw))
    s, raw = call("POST", "/v1/chat/completions", uk, dict(body, requirements={"languages": ["cobol>=99"]}))
    check("request with unmet requirements is refused (503)", s == 503, (s, raw))
    s, raw = call("POST", "/v1/chat/completions", uk, dict(body, requirements={"language": ["python"]}))
    check("request with an unknown requirements key is refused (400)", s == 400, (s, raw))


def api_route_checks(uk):
    """Checks for the Go gateway's catalog and API routes (docs/features/gateway-api-routes.md).

    Runs with the smoke user key while the node is routed. Security: also checks that a key limited
    to another model neither lists nor calls MODEL (same 404 as an unknown model, CWE-639) and that
    a user key cannot pull (admin only, NIST AC-6). The limited key is revoked at the end.
    """
    s, raw = call("GET", "/v1/models", uk)
    ids = [m.get("id") for m in js(raw).get("data", [])]
    check("live /v1/models lists the routed model", s == 200 and MODEL in ids, (s, ids))
    s, raw = call("GET", "/api/ps", uk)
    check("/api/ps lists the routed model", s == 200 and MODEL in [m.get("name") for m in js(raw).get("models", [])], (s, raw))
    s, raw = call("POST", "/api/show", uk, {"model": MODEL})
    check("/api/show answers without the modelfile", s == 200 and "modelfile" not in js(raw), (s, raw))
    s, raw = call("POST", "/v1/completions", uk, {"model": MODEL, "prompt": "Say hello.", "max_tokens": 16})
    txt = ((js(raw).get("choices") or [{}])[0]).get("text", "")
    check("/v1/completions returns text through the node", s == 200 and bool(txt.strip()), (s, raw))
    s, raw = call("POST", "/v1/embeddings", uk, {"model": MODEL, "input": "hello"})
    # Attached nodes have no embedding command yet: a clear 503, or vectors if an HTTP node serves it.
    check("/v1/embeddings answers vectors or a clear 503 for attached-only models",
          (s == 200 and js(raw).get("data")) or (s == 503 and b"offers embeddings" in raw), (s, raw))
    s, _ = call("POST", "/api/pull", uk, {"model": MODEL, "local": True})
    check("user key cannot pull (403)", s == 403, s)
    s, raw = call("POST", "/v1/admin/keys", ADMIN, {"name": "smoke-scoped", "models": ["not-" + MODEL]})
    sk, skid = js(raw).get("key", ""), js(raw).get("id", "")
    try:
        s1, raw1 = call("GET", "/v1/models", sk)
        s2, _ = call("POST", "/v1/chat/completions", sk,
                     {"model": MODEL, "messages": [{"role": "user", "content": "hi"}], "stream": False})
        check("key limited to another model neither lists nor calls it (404)",
              s1 == 200 and js(raw1).get("data") == [] and s2 == 404, (s1, s2))
    finally:
        if skid:
            call("DELETE", f"/v1/admin/keys/{skid}", ADMIN)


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
        doc, att = attached_live_node()
        claimed = (att or {}).get("claimed") or {}
        # The node entrypoint reports cores and RAM (cgroup limit or the node's own detection)
        # instead of the fixed 2 cores / 4 GB it used to write.
        check("attached node reports its CPU cores and RAM",
              att is not None and int(claimed.get("cpu_cores") or 0) >= 1 and float(claimed.get("ram_gb") or 0) > 0,
              doc)
        if NODE_APPROVAL:
            s, raw = call("GET", "/v1/status", ADMIN)
            check("new node awaits approval and is not routed",
                  att is not None and doc.get("approval_required") is True and att.get("approved") is False
                  and att.get("routed") is False and js(raw).get("nodes") == [], (doc, raw))
            probe = {"model": MODEL, "messages": [{"role": "user", "content": "hi"}], "stream": False}
            s, _ = call("POST", "/v1/chat/completions", ADMIN, probe)
            check("unapproved node gets no work (503)", s == 503, s)
            s, raw = call("POST", "/v1/admin/nodes/approve", ADMIN,
                          {"peer_id": (att or {}).get("peer_id", ""), "max_vram_gb": 0,
                           "max_ram_gb": APPROVE_RAM_GB, "max_cpu_cores": APPROVE_CPU_CORES})
            check("admin approves the node with hardware limits", s == 200, raw)
        else:
            check("approval is off unless configured", doc.get("approval_required") is False, doc)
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
        if NODE_APPROVAL and online:
            n = online[0]
            want_ram = min(float(claimed.get("ram_gb") or 0), APPROVE_RAM_GB)
            want_cores = min(int(claimed.get("cpu_cores") or 0), APPROVE_CPU_CORES)
            check("gateway routes with the approved limits, not the claim",
                  n.get("vram_gb") == 0 and abs(float(n.get("ram_gb") or 0) - want_ram) < 0.01
                  and n.get("cpu_cores") == want_cores, (n, claimed))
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
                if not EXPECT_NODE_OFFLINE:
                    check_platform(uk, body)
                api_route_checks(uk)
    finally:
        if kid:
            s, raw = call("DELETE", f"/v1/admin/keys/{kid}", ADMIN)
            check("smoke API key revoked", s == 200, s)
            s, _ = call("GET", "/v1/usage", uk)
            check("revoked smoke key rejected", s == 401, s)
    if NODE_APPROVAL and not EXPECT_UNAVAILABLE and not EXPECT_NODE_OFFLINE and online:
        _, att = attached_live_node(want_caps=False)
        pid = (att or {}).get("peer_id", "")
        s, raw = call("DELETE", f"/v1/admin/nodes/approved/{pid}", ADMIN)
        check("admin revokes the node's approval", s == 200, raw)
        left = None
        for _ in range(15):
            s, raw = call("GET", "/v1/status", ADMIN)
            left = js(raw).get("nodes")
            if left == []:
                break
            time.sleep(1)
        check("revoked node leaves routing at once", left == [], raw)
    print(f"{sum(results)}/{len(results)} checks passed")
    return 0 if all(results) else 1


if __name__ == "__main__":
    sys.exit(main())
