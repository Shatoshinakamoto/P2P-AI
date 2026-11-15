"""PC run B helper: list attached nodes on the volunteer gateway and approve the first one.
SECURITY: TLS verified against the stack's own CA (CWE-295); the admin key is read from the file and never printed."""
import http.client, json, ssl, sys
d = sys.argv[1]
ctx = ssl.create_default_context(cafile=d + "/tls/ca/ca.pem")
key = open(d + "/secrets/admin_key").read().strip()
def call(method, path, body=None):
    c = http.client.HTTPSConnection("127.0.0.1", 8080, context=ctx, timeout=20)
    c.request(method, path, body=json.dumps(body) if body is not None else None,
              headers={"Authorization": "Bearer " + key, "Content-Type": "application/json"})
    r = c.getresponse(); return r.status, json.loads(r.read(1 << 20) or b"null")
s, att = call("GET", "/v1/admin/nodes/attached")
print("attached", s, "approval_required", att["approval_required"])
for n in att["nodes"]:
    print(" node", n["peer_id"][:8], n["node_name"], "approved", n.get("approved"), "routed", n["routed"], n["models"])
if not att["nodes"]:
    sys.exit(1)
s, _ = call("POST", "/v1/admin/nodes/approve", {"peer_id": att["nodes"][0]["peer_id"]})
print("approve", s)
s, att = call("GET", "/v1/admin/nodes/attached")
for n in att["nodes"]:
    print(" node", n["peer_id"][:8], n["node_name"], "approved", n.get("approved"), "routed", n["routed"], n["models"])
