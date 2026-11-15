"""PC run helper (rs5): through the volunteer gateway, list what the node serves and ask for one embedding.
SECURITY: TLS verified against the stack's own CA (CWE-295); the admin key and the made key are never printed;
the made key is deleted at the end (NIST AC-2)."""
import http.client, json, ssl, sys
d = sys.argv[1]
ctx = ssl.create_default_context(cafile=d + "/tls/ca/ca.pem")
admin = open(d + "/secrets/admin_key").read().strip()
def call(method, path, key, body=None):
    c = http.client.HTTPSConnection("127.0.0.1", 8080, context=ctx, timeout=120)
    c.request(method, path, body=json.dumps(body) if body is not None else None,
              headers={"Authorization": "Bearer " + key, "Content-Type": "application/json"})
    r = c.getresponse(); raw = r.read(1 << 22)
    try: return r.status, json.loads(raw or b"null")
    except ValueError: return r.status, None
s, att = call("GET", "/v1/admin/nodes/attached", admin)
for n in att.get("nodes", []):
    print("node models:", n["models"])
s, k = call("POST", "/v1/admin/keys", admin, {"name": "embed-check", "models": ["embeddinggemma:latest"]})
kid, secret = k.get("id") or k.get("key_id"), k.get("key") or k.get("secret")
print("key made", s)
try:
    import time
    for attempt in range(1, 7):  # the node may still be loading the embedding model; retry like a client
        s, e = call("POST", "/v1/embeddings", secret, {"model": "embeddinggemma:latest", "input": ["hello world", "a second text"]})
        if s == 200:
            break
        print("attempt", attempt, "status", s, (e or {}).get("error", {}).get("code") if isinstance((e or {}).get("error"), dict) else "")
        time.sleep(10)
    data = (e or {}).get("data") or []
    print("embeddings status", s, "vectors", len(data), "dims", len(data[0]["embedding"]) if data else 0)
    ok = s == 200 and len(data) == 2 and len(data[0]["embedding"]) > 0
finally:
    print("key deleted", call("DELETE", "/v1/admin/keys/" + str(kid), admin)[0])
sys.exit(0 if ok else 1)
