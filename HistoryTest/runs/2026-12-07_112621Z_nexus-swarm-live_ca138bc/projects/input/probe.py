"""probe.py -- E10 live probe (test only): sign a grant with the test gateway's node key, hand it to both runtimes,
then call the head's swarm generate route directly and print the runtime's own answer (no secrets printed).
Security: reads keys and tokens from owner-only files of a throwaway test stack on loopback; nothing leaves the host."""
import json, os, sys, time, urllib.request, urllib.error
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey
D = "/tmp/e10live"
tok = open(f"{D}/rt.tok").read().strip()
priv = Ed25519PrivateKey.from_private_bytes(bytes.fromhex(open(f"{D}/gw-node.key").read().strip()[:64]))
def call(port, method, path, body=None):
    req = urllib.request.Request(f"http://127.0.0.1:{port}{path}", method=method,
        data=None if body is None else json.dumps(body).encode(), headers={"Authorization": "Bearer " + tok, "Content-Type": "application/json"})
    try:
        with urllib.request.urlopen(req, timeout=120) as r: return r.status, json.loads(r.read() or b"{}")
    except urllib.error.HTTPError as e: return e.code, json.loads(e.read() or b"{}")
s1, s2 = call(11461, "GET", "/nexus/p2p/swarm")[1], call(11462, "GET", "/nexus/p2p/swarm")[1]
m = s2["models"][0]
now = int(time.time())
iss = priv.public_key().public_bytes_raw().hex()
gid, nonce = os.urandom(16).hex(), os.urandom(16).hex()
text = (f'{{"expires":{now+600},"gateway_id":"gw-e10-live","grant_id":"{gid}","issuer_key":"{iss}","kind":"inference",'
        f'"members":[{{"key":"{s2["key"]}","layers":[0,12],"role":"head"}},{{"key":"{s1["key"]}","layers":[12,24],"role":"stage"}}],'
        f'"model_sha256":"{m["base_sha256"]}","nonce":"{nonce}","not_before":{now},"single_use":true,"swarm_id":"{m["swarm_id"]}","trust":"trusted","v":1}}')
sig = priv.sign(b"P2P-AI-NEXUS-GRANT-V1\n" + text.encode()).hex()
for p in (11461, 11462): print("grant", p, call(p, "POST", "/nexus/p2p/swarm/grant", {"grant": text, "sig": sig}))
print("generate", call(11462, "POST", "/nexus/p2p/swarm/generate", {"model": m["name"], "prompt": "The capital of France is", "max_tokens": 8, "stages": 1, "local_layers": 12}))
