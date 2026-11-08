"""Trust-level tests for the Python gateway (docs/features/gateway-trust-levels.md, docs/public-network.md section 2).

What they prove:
  - a node never picks its own level (CWE-807): the static GATEWAY_OLLAMA_URL node is private, enrolled nodes get
    GATEWAY_NODE_TRUST, and a trust field in the registration body is ignored;
  - only an admin changes a level (NIST AC-3/AC-6), the change applies at once, and re-registration resets it;
  - every routing stage (climb order, tiered drafts, failover, distributed cluster, embeddings) uses only nodes at or
    above the required level, and the gateway fails closed with 503 no_eligible_node (NIST AC-4, SC-24, CWE-636);
  - X-P2P-Trust only raises the key's level, and unknown or repeated values are refused (CWE-20);
  - catalogs list only models the key may use; jobs show the level, never the node (CWE-200);
  - state files without min_trust, or with an unknown value, never widen a key.
Network: loopback only (aiohttp test servers and mock nodes).
"""
import json
import os
import tempfile
import unittest

from aiohttp.test_utils import TestClient, TestServer

from p2p_gateway.config import Config, ConfigError
from p2p_gateway.core import KeyStore, meets_trust, parse_trust, stricter_trust
from p2p_gateway.server import make_app
from tests.mocknode import make_mock

ADMIN = "admin-key-0123456789"
ENROLL = "enroll-token-0123456789"
SIGN = "sign-key"
TRUST_ERR = "no_eligible_node"


class Unit(unittest.TestCase):
    def test_levels_parse_and_order(self):
        self.assertEqual(parse_trust("private"), "private")
        for bad in ("Private", " trusted", "admin", "", None, 1):
            self.assertIsNone(parse_trust(bad), bad)
        self.assertTrue(meets_trust("private", "trusted"))
        self.assertTrue(meets_trust("trusted", "trusted"))
        self.assertFalse(meets_trust("public", "trusted"))
        self.assertFalse(meets_trust("bogus", "public"))  # unknown levels never match (fail closed)
        self.assertEqual(stricter_trust("trusted", "public"), "trusted")
        self.assertEqual(stricter_trust("trusted", "private"), "private")

    def test_config(self):
        c = Config.from_env({"GATEWAY_ADMIN_KEY": ADMIN, "GATEWAY_NODE_TRUST": "public", "GATEWAY_DEFAULT_MIN_TRUST": "private"})
        self.assertEqual((c.node_trust, c.default_min_trust), ("public", "private"))
        d = Config.from_env({"GATEWAY_ADMIN_KEY": ADMIN})
        self.assertEqual((d.node_trust, d.default_min_trust), ("trusted", "trusted"))
        # SECURITY: the shared enrollment token can never mean private.
        for k, v in (("GATEWAY_NODE_TRUST", "private"), ("GATEWAY_NODE_TRUST", "PUBLIC"), ("GATEWAY_DEFAULT_MIN_TRUST", "x")):
            with self.assertRaises(ConfigError, msg=f"{k}={v}"):
                Config.from_env({"GATEWAY_ADMIN_KEY": ADMIN, k: v})

    def test_state_file_never_widens_a_key(self):
        with tempfile.TemporaryDirectory() as d:
            path = os.path.join(d, "state.json")
            a = KeyStore(ADMIN, 100, path, "trusted")
            k, _ = a.create("p", "user", None, None, None, "public")
            a.save()
            with open(path) as f:
                disk = json.load(f)
            self.assertEqual(disk["keys"][0]["min_trust"], "public")
            self.assertEqual(KeyStore(ADMIN, 100, path, "private").keys[k.id].min_trust, "public")
            # An old file (no min_trust) and a hand-edited bad value both get the operator's default, never public.
            old = dict(disk["keys"][0])
            del old["min_trust"]
            bad = {**disk["keys"][0], "id": "kbad", "hash": "00", "min_trust": "everyone"}
            disk["keys"] = [old, bad]
            with open(path, "w") as f:
                json.dump(disk, f)
            b = KeyStore(ADMIN, 100, path, "private")
            self.assertEqual(b.keys[k.id].min_trust, "private")
            self.assertEqual(b.keys["kbad"].min_trust, "private")
            self.assertEqual(b.keys["admin-root"].min_trust, "private")
            with self.assertRaises(ValueError):
                b.create("x", "user", None, None, None, "Public")


class E2E(unittest.IsolatedAsyncioTestCase):
    async def start(self, **over):
        self.servers = getattr(self, "servers", [])
        cfg = dict(admin_key=ADMIN, enroll_token=ENROLL, signing_key=SIGN, rebalance_interval_sec=3600, ip_rate_rps=1000,
                   ip_rate_burst=1000, key_rate_rps=1000, key_rate_burst=1000, node_trust="public")
        cfg.update(over)
        self.cfg = Config(**cfg)
        self.cfg.validate()
        app, self.gw = make_app(self.cfg)
        self.client = TestClient(TestServer(app))
        await self.client.start_server()

    async def asyncTearDown(self):
        await self.client.close()
        for s in self.servers:
            await s.close()

    async def mock(self, name):
        app, st = make_mock(name, SIGN.encode())
        srv = TestServer(app)
        await srv.start_server()
        self.servers.append(srv)
        return srv, st

    async def add_node(self, name, vram, kind="gpu", models=None, extra=None):
        srv, st = await self.mock(name)
        r = await self.client.post("/v1/nodes/register", headers=self.H(ENROLL), json={
            "name": name, "kind": kind, "vram_gb": vram, "ram_gb": 64, "cpu_cores": 8,
            "endpoint": f"http://127.0.0.1:{srv.port}", "models": models or [], **(extra or {})})
        self.assertEqual(r.status, 201, await r.text())
        return st, srv

    @staticmethod
    def H(k=ADMIN, **extra):
        return {"Authorization": "Bearer " + k, **extra}

    async def key(self, min_trust=None, expect=201):
        body = {"name": "t"}
        if min_trust is not None:
            body["min_trust"] = min_trust
        r = await self.client.post("/v1/admin/keys", headers=self.H(), json=body)
        self.assertEqual(r.status, expect, await r.text())
        return await r.json()

    async def chat(self, key, headers=None, model="m", path="/v1/chat/completions"):
        r = await self.client.post(path, headers=self.H(key, **(headers or {})),
                                   json={"model": model, "messages": [{"role": "user", "content": "secret"}], "stream": False})
        return r.status, await r.json(), r.headers

    async def node_id(self, name):
        st = await (await self.client.get("/v1/status", headers=self.H())).json()
        return next(n["id"] for n in st["nodes"] if n["name"] == name)

    async def set_trust(self, name, t, key=ADMIN):
        r = await self.client.post(f"/v1/admin/nodes/{await self.node_id(name)}/trust", headers=self.H(key), json={"trust": t})
        return r.status, await r.json()

    @staticmethod
    def code(j):
        return j["error"]["code"] if isinstance(j.get("error"), dict) else j.get("error")

    async def test_public_nodes_never_serve_trusted_keys(self):
        await self.start()
        st, srv = await self.add_node("pub", 8, extra={"trust": "private"})  # SECURITY: ignored
        status = await (await self.client.get("/v1/status", headers=self.H())).json()
        self.assertEqual(status["nodes"][0]["trust"], "public")
        self.assertEqual((status["gateway"]["node_trust"], status["gateway"]["default_min_trust"]), ("public", "trusted"))
        k = await self.key()
        self.assertEqual(k["min_trust"], "trusted")
        s, j, h = await self.chat(k["key"])
        self.assertEqual((s, self.code(j)), (503, TRUST_ERR))
        self.assertEqual(h.get("Retry-After"), "2")
        s, _, _ = await self.chat(k["key"], path="/api/chat")
        self.assertEqual(s, 503)
        # The header cannot lower the key's level.
        s, j, _ = await self.chat(k["key"], {"X-P2P-Trust": "public"})
        self.assertEqual(self.code(j), TRUST_ERR)
        self.assertEqual(st["calls"], [])
        # A key only lists models it may use; embeddings follow the same rule.
        models = await (await self.client.get("/v1/models", headers=self.H(k["key"]))).json()
        self.assertEqual(models["data"], [])
        r = await self.client.post("/v1/embeddings", headers=self.H(k["key"]), json={"model": "m", "input": ["secret"]})
        self.assertEqual((r.status, self.code(await r.json())), (503, TRUST_ERR))
        self.assertEqual(st["embeds"], [])

        # A key an admin opened to public nodes works and lists the model.
        pk = await self.key("public")
        self.assertEqual(pk["min_trust"], "public")
        st2, _ = await self.add_node("pub", 8, models=["m"])  # same name: replaces the node, still public
        models = await (await self.client.get("/v1/models", headers=self.H(pk["key"]))).json()
        self.assertEqual([m["id"] for m in models["data"]], ["m"])
        s, _, h = await self.chat(pk["key"])
        self.assertEqual(s, 200)
        self.assertEqual(len(st2["calls"]), 1)
        job = await (await self.client.get("/v1/jobs/" + h["X-P2P-Job-Id"], headers=self.H(pk["key"]))).json()
        # The job shows the required level, never which node served it or where it is.
        self.assertEqual(job["trust"], "public")
        self.assertNotIn("node", job)
        # ...but the header still raises it for one request, and unknown or repeated values are refused.
        s, j, _ = await self.chat(pk["key"], {"X-P2P-Trust": "trusted"})
        self.assertEqual(self.code(j), TRUST_ERR)
        s, _, _ = await self.chat(pk["key"], {"X-P2P-Trust": "Private"})
        self.assertEqual(s, 400)
        r = await self.client.post("/v1/chat/completions", headers=[("Authorization", "Bearer " + pk["key"]),
                                   ("X-P2P-Trust", "public"), ("X-P2P-Trust", "private")],
                                   json={"model": "m", "messages": [{"role": "user", "content": "x"}]})
        self.assertEqual(r.status, 400)
        self.assertEqual(len(st2["calls"]), 1)
        # Unknown models stay no_capacity, and min_trust is allow-listed.
        s, j, _ = await self.chat(k["key"], model="nope:405b")
        self.assertEqual(self.code(j), "no_capacity")
        for v in ("admin", "", 3, "Public"):
            await self.key(v, expect=400)

    async def test_only_admin_raises_and_reregistration_resets(self):
        await self.start()
        st, srv = await self.add_node("contrib", 8)
        k = await self.key()
        user = await self.key("public")
        nid = await self.node_id("contrib")
        path = f"/v1/admin/nodes/{nid}/trust"
        self.assertEqual((await self.client.post(path, headers=self.H(user["key"]), json={"trust": "trusted"})).status, 403)
        self.assertEqual((await self.client.post(path, json={"trust": "trusted"})).status, 401)
        self.assertEqual((await self.client.post(path, headers=self.H(), json={"trust": "root"})).status, 400)
        self.assertEqual((await self.client.post("/v1/admin/nodes/nope/trust", headers=self.H(), json={"trust": "trusted"})).status, 404)
        s, j = await self.set_trust("contrib", "trusted")
        self.assertEqual((s, j), (200, {"id": nid, "name": "contrib", "trust": "trusted"}))
        self.assertEqual((await self.chat(k["key"]))[0], 200)
        self.assertEqual(len(st["calls"]), 1)
        self.assertEqual(self.code((await self.chat(k["key"], {"X-P2P-Trust": "private"}))[1]), TRUST_ERR)
        # Lowering applies at once.
        await self.set_trust("contrib", "public")
        self.assertEqual(self.code((await self.chat(k["key"]))[1]), TRUST_ERR)
        self.assertEqual(len(st["calls"]), 1)
        # A node that registers again under the same name starts again at GATEWAY_NODE_TRUST.
        await self.set_trust("contrib", "trusted")
        r = await self.client.post("/v1/nodes/register", headers=self.H(ENROLL), json={
            "name": "contrib", "kind": "gpu", "vram_gb": 8, "endpoint": f"http://127.0.0.1:{srv.port}"})
        self.assertEqual(r.status, 201)
        status = await (await self.client.get("/v1/status", headers=self.H())).json()
        self.assertEqual([n["trust"] for n in status["nodes"]], ["public"])

    async def test_static_ollama_node_is_private(self):
        local, local_st = await self.mock_static()
        await self.start(node_trust="trusted", ollama_url=f"http://127.0.0.1:{local.port}")
        st, _ = await self.add_node("contrib", 80)
        status = await (await self.client.get("/v1/status", headers=self.H())).json()
        levels = {n["name"]: n["trust"] for n in status["nodes"]}
        self.assertEqual(levels, {"local-ollama": "private", "contrib": "trusted"})
        # The static node lists its models from the mock's /api/tags (mock:7b); the contributor serves any model.
        pk = await self.key("private")
        for _ in range(3):
            self.assertEqual((await self.chat(pk["key"], model="mock:7b"))[0], 200)
        k = await self.key()
        self.assertEqual((await self.chat(k["key"], {"X-P2P-Trust": "private"}, model="mock:7b"))[0], 200)
        self.assertEqual((len(local_st["calls"]), len(st["calls"])), (4, 0))

    async def mock_static(self):
        self.servers = getattr(self, "servers", [])
        app, st = make_mock("local", SIGN.encode())
        srv = TestServer(app)
        await srv.start_server()
        self.servers.append(srv)
        return srv, st

    async def test_tiered_drafts_and_failover_stay_at_level(self):
        await self.start(routing_mode="tiered")
        low, _ = await self.add_node("low", 4)
        mid, _ = await self.add_node("mid", 20)
        top, _ = await self.add_node("top", 80)
        await self.set_trust("mid", "trusted")
        await self.set_trust("top", "trusted")
        k = await self.key()
        self.assertEqual((await self.chat(k["key"]))[0], 200)
        self.assertEqual((len(low["calls"]), len(mid["calls"]), len(top["calls"])), (0, 1, 1))  # public node saw nothing
        # Failover never escalates to a public node.
        mid["fail"] = top["fail"] = True
        s, _, _ = await self.chat(k["key"], {"X-P2P-Mode": "climb"})
        self.assertEqual(s, 502)
        self.assertEqual(low["calls"], [])

    async def test_distributed_cluster_honours_level(self):
        await self.start(distributed_models=["dist:405b"])
        d, _ = await self.add_node("dist", 0, kind="distributed", models=["dist:405b"])
        k = await self.key()
        s, j, _ = await self.chat(k["key"], model="dist:405b")
        self.assertEqual((s, self.code(j)), (503, TRUST_ERR))
        self.assertEqual(d["calls"], [])


if __name__ == "__main__":
    unittest.main()
