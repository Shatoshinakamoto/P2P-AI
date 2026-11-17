"""TandemForge -> real P2P-AI Go gateway (ADR-0006 phase 1) end-to-end check.

Needs: a Go gateway on 127.0.0.1:18080 with a mock Ollama behind it, and the admin key in the file given as
argv[1]. Creates a user key, writes it to an owner-only key file, then drives tandemforge.model_router and the
P2PAIProvider. Prints one PASS/FAIL line per check; exit code 1 on any failure. The key is never printed.
"""
import asyncio, json, os, sys, tempfile, urllib.request

GW = "http://127.0.0.1:18080"
admin = open(sys.argv[1]).read().strip()
req = urllib.request.Request(GW + "/v1/admin/keys", data=json.dumps({"name": "tandemforge-e2e"}).encode(),
                             headers={"Authorization": "Bearer " + admin, "Content-Type": "application/json"})
created = json.loads(urllib.request.urlopen(req, timeout=10).read())
user_key = [REDACTED:secret]"key") or created.get("secret") or (created.get("api_key") or {}).get("key")
assert user_key, "no key in create answer: fields " + ",".join(created)
kdir = tempfile.mkdtemp()
kfile = os.path.join(kdir, "gateway.key")
fd = os.open(kfile, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
os.write(fd, user_key.encode()); os.close(fd)

os.environ.update(P2P_AI_GATEWAY_URL=GW, P2P_AI_KEY_FILE=kfile, TANDEMFORGE_MODEL_RETRIES="0")
os.environ.pop("P2P_AI_KEY", None)
from tandemforge import model_router, p2pai_gateway  # noqa: E402
from tandemforge.providers.p2pai import P2PAIProvider  # noqa: E402

fails = 0
def check(name, ok, detail=""):
    global fails
    fails += 0 if ok else 1
    print(("PASS " if ok else "FAIL ") + name + (f" ({detail})" if detail else ""))

async def main():
    os.environ.pop("TANDEMFORGE_P2PAI_EGRESS", None)
    try:
        await model_router.complete([{"role": "user", "content": "hi"}], provider="p2pai", model="tiny:1b")
        check("egress off refuses chat", False)
    except model_router.ModelError as e:
        check("egress off refuses chat", "TANDEMFORGE_P2PAI_EGRESS" in str(e))
    prov = P2PAIProvider(timeout=10)
    h = await prov.health()
    check("health ok with key file", h.ok, f"{h.latency_ms:.0f} ms" if h.latency_ms else str(h.error))
    ids = [m.model_id for m in await prov.list_models()]
    check("gateway lists the mock model", "tiny:1b" in ids, ",".join(ids))
    os.environ["TANDEMFORGE_P2PAI_EGRESS"] = "allow"
    r = await model_router.complete([{"role": "user", "content": "say hi"}], provider="p2pai", model="tiny:1b")
    check("chat answered through the gateway", bool(r.content) and r.provider == "p2pai", repr(r.content[:40]))
    r2 = await model_router.complete([{"role": "user", "content": "say hi"}], provider="p2p-ai")
    check("auto-pick model from the gateway", r2.model == "tiny:1b", r2.model)
    with open(kfile, "w") as f:
        f.write("p2pk_wrong_key_0123456789abcdef")
    h2 = await prov.health()
    check("wrong key refused, key not echoed", (not h2.ok) and "wrong" not in (h2.error or ""), h2.error or "")
    st = p2pai_gateway.describe()
    check("status hides the key", user_key not in json.dumps(st))

asyncio.run(main())
sys.exit(1 if fails else 0)
