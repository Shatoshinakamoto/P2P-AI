"""swarm_live.py -- ADR-038 E10 live check (test only) on a throwaway loopback stack: Go gateway (GATEWAY_NEXUS_SWARM=on),
two Go nodes (nexus_swarm_grants) and two nexus-runtime serve --profile p2p-ai processes sharing qwen2.5 0.5B.

Checks: (1) each runtime reports the swarm model with its layer count; (2) POST /v1/nexus/swarm through the gateway:
the Go-signed grant must be accepted by both real runtimes (otherwise 503 swarm_grant_refused); (3) a grant signed here
with the gateway's test node key is accepted by both runtimes; the same text with a flipped signature byte and a grant
from an unpinned key are refused; (4) the head's generate answer is printed as is.

Security: keys and tokens are read from owner-only files and never printed; everything stays on 127.0.0.1."""
import json, os, sys, time, urllib.request, urllib.error
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey
D = sys.argv[1]
tok = open(f"{D}/rt.tok").read().strip()
user = open(f"{D}/user.key").read().strip()
priv = Ed25519PrivateKey.from_private_bytes(bytes.fromhex(open(f"{D}/gw-node.key").read().strip()[:64]))
ok_all = True
def check(name, cond, detail=""):
    global ok_all
    ok_all &= bool(cond)
    print(("PASS " if cond else "FAIL ") + name + (f" -- {detail}" if detail else ""))
def call(url, method, body=None, bearer=tok):
    req = urllib.request.Request(url, method=method, data=None if body is None else json.dumps(body).encode(),
                                 headers={"Authorization": "Bearer " + bearer, "Content-Type": "application/json"})
    try:
        with urllib.request.urlopen(req, timeout=180) as r: return r.status, json.loads(r.read() or b"{}")
    except urllib.error.HTTPError as e: return e.code, json.loads(e.read() or b"{}")
rt = {p: f"http://127.0.0.1:{p}" for p in (11461, 11462)}
st = {p: call(rt[p] + "/nexus/p2p/swarm", "GET")[1] for p in rt}
for p, s in st.items():
    m = (s.get("models") or [{}])[0]
    check(f"runtime {p} in the model swarm with layers", s.get("running") and s.get("grants_accept") and m.get("layers") == 24, f"layers={m.get('layers')}")
check("both runtimes share one swarm id", st[11461]["models"][0]["swarm_id"] == st[11462]["models"][0]["swarm_id"])
c, r = call("http://127.0.0.1:18080/v1/nexus/swarm", "POST", {"model": "qwen.gguf", "prompt": "The capital of France is", "max_tokens": 8}, bearer=user)
code = (r.get("error") or {}).get("code")
print("gateway /v1/nexus/swarm ->", c, json.dumps(r)[:300])
check("gateway grant accepted by both runtimes (not swarm_grant_refused / no_capacity)", c == 200 or code == "swarm_run_failed", f"{c} {code}")
now = int(time.time())
m = st[11462]["models"][0]
def grant(signer, head, stage):
    iss = signer.public_key().public_bytes_raw().hex()
    t = (f'{{"expires":{now+600},"gateway_id":"gw-e10-live","grant_id":"{os.urandom(16).hex()}","issuer_key":"{iss}","kind":"inference",'
         f'"members":[{{"key":"{head}","layers":[0,12],"role":"head"}},{{"key":"{stage}","layers":[12,24],"role":"stage"}}],'
         f'"model_sha256":"{m["base_sha256"]}","nonce":"{os.urandom(16).hex()}","not_before":{now},"single_use":true,"swarm_id":"{m["swarm_id"]}","trust":"trusted","v":1}}')
    return t, signer.sign(b"P2P-AI-NEXUS-GRANT-V1\n" + t.encode()).hex()
text, sig = grant(priv, st[11462]["key"], st[11461]["key"])
bad = sig[:-2] + ("00" if sig[-2:] != "00" else "01")
for p in rt:
    check(f"runtime {p} refuses a flipped signature", call(rt[p] + "/nexus/p2p/swarm/grant", "POST", {"grant": text, "sig": bad})[0] != 200)
t2, s2 = grant(Ed25519PrivateKey.generate(), st[11462]["key"], st[11461]["key"])
for p in rt:
    check(f"runtime {p} refuses an unpinned issuer", call(rt[p] + "/nexus/p2p/swarm/grant", "POST", {"grant": t2, "sig": s2})[0] != 200)
for p in rt:
    c2, r2 = call(rt[p] + "/nexus/p2p/swarm/grant", "POST", {"grant": text, "sig": sig})
    check(f"runtime {p} accepts the gateway-key grant", c2 == 200 and r2.get("ok"), json.dumps(r2))
c3, r3 = call(rt[11462] + "/nexus/p2p/swarm/generate", "POST", {"model": m["name"], "prompt": "The capital of France is", "max_tokens": 8, "stages": 1, "local_layers": 12})
print("head generate ->", c3, json.dumps(r3)[:300])
print("STAGED GENERATION:", "ran" if c3 == 200 else "did not run (see answer)")
sys.exit(0 if ok_all else 1)
