"""Tests for the model catalog (p2p_gateway/model_catalog.py, GATEWAY_MODEL_CATALOG_FILE).

The same rules as the Go gateway's models_catalog_test.go, for this gateway's nodes (the local Ollama reports
digests; HTTP-registered and distributed nodes cannot). Security cases covered:
  - the file: unknown keys, wrong types, bad names (URL, upper case, "..", spaces), bad digests, sources outside
    allowed_sources, duplicates, size and count caps, and a group-writable file or a FIFO all stop start-up
    (CWE-20, CWE-732, CWE-770, CWE-829, fail closed CWE-636);
  - routing: an unlisted model answers 404 on every route, like an unknown one (CWE-204); a listed model reaches
    only a node that proves the pinned digest, so a tag swap on the local Ollama and HTTP nodes without a digest get
    no work (CWE-494, CWE-345);
  - /api/pull: only catalog models, always the pinned digest, which is checked after the pull (CWE-494);
  - GATEWAY_MODEL_AUTO_PROVISION is refused (it needs attached nodes, Go only).
Run: python -m unittest discover -s . -t . -p "test_*.py"
"""
import json
import os
import stat
import sys
import tempfile
import unittest

from aiohttp.test_utils import TestClient, TestServer

from p2p_gateway.config import Config, ConfigError
from p2p_gateway.model_catalog import (MAX_CATALOG_FILE_BYTES, MAX_CATALOG_MODELS, CatalogError, load_model_catalog,
                                       parse_model_catalog)
from p2p_gateway.server import make_app
from tests.mocknode import make_mock
from tests.test_api_routes import ADMIN, DIGEST, ENROLL, SIGN, make_ollama

OTHER = "b" * 64
ENV = {"GATEWAY_ADMIN_KEY": ADMIN}


def doc(models=None, **top):
    d = {"version": 1, "models": models if models is not None else [{"name": "local:1b", "digest": "sha256:" + DIGEST}]}
    d.update(top)
    return json.dumps(d).encode()


def write_catalog(dirname, data, mode=0o600):
    path = os.path.join(dirname, "catalog.json")
    with open(path, "wb") as f:
        f.write(data)
    os.chmod(path, mode)
    return path


class Parse(unittest.TestCase):
    def test_valid(self):
        c = parse_model_catalog(doc([{"name": "local:1b", "digest": "sha256:" + DIGEST, "vram_gb": 1.5},
                                     {"name": "hf.co/org/model:Q4_K_M", "digest": OTHER, "auto_provision": True}],
                                    allowed_sources=["registry.ollama.ai", "hf.co"]))
        self.assertEqual(c.sources, ["hf.co", "registry.ollama.ai"])
        self.assertEqual(c.lookup("local:1b").digest, DIGEST)
        self.assertEqual(c.lookup("hf.co/org/model:Q4_K_M").source, "hf.co")
        self.assertIsNone(c.lookup("local:3b"))
        self.assertEqual(c.sizes(), {"local:1b": 1.5})
        self.assertEqual(c.public()[1], {"name": "local:1b", "digest": "sha256:" + DIGEST, "source": "registry.ollama.ai",
                                         "auto_provision": False, "vram_gb": 1.5})
        # "m" and "m:latest" are one model
        c = parse_model_catalog(doc([{"name": "m", "digest": DIGEST}]))
        self.assertIsNotNone(c.lookup("m:latest"))
        self.assertEqual(c.sources, ["registry.ollama.ai"])  # deny by default: only Ollama's registry

    def test_refused(self):
        entry = {"name": "local:1b", "digest": DIGEST}
        bad = {
            "not json": b"{",
            "not an object": b"[]",
            "trailing data": doc() + b" {}",
            "unknown top key": doc(allowed_source=["hf.co"]),
            "duplicate key": b'{"version": 1, "version": 1, "models": []}',
            "version 2": doc(version=2),
            "version 1.0": doc(version=1.0),
            "version true": doc(version=True),
            "no models": doc([]),
            "too many models": doc([{"name": f"m{i}", "digest": DIGEST} for i in range(MAX_CATALOG_MODELS + 1)]),
            "too many sources": doc(allowed_sources=[f"h{i}.example.org" for i in range(33)]),
            "source with scheme": doc(allowed_sources=["https://hf.co"]),
            "source with port": doc(allowed_sources=["hf.co:443"]),
            "source not a list": doc(allowed_sources="hf.co"),
            "unknown model key": doc([{**entry, "url": "http://x"}]),
            "model not an object": doc(["local:1b"]),
            "name with scheme": doc([{"name": "http://evil.example/m", "digest": DIGEST}]),
            "name upper case": doc([{"name": "Local:1b", "digest": DIGEST}]),
            "name with dots": doc([{"name": "a..b", "digest": DIGEST}]),
            "name with space": doc([{"name": "a b", "digest": DIGEST}]),
            "name with newline": doc([{"name": "local:1b\n", "digest": DIGEST}]),
            "name with credentials": doc([{"name": "user:pw@hf.co/m", "digest": DIGEST}]),
            "short digest": doc([{"name": "m", "digest": "sha256:abc"}]),
            "upper-case digest": doc([{"name": "m", "digest": DIGEST.upper()}]),
            "md5 digest": doc([{"name": "m", "digest": "md5:" + "a" * 32}]),
            "negative vram": doc([{**entry, "vram_gb": -1}]),
            "huge vram": doc([{**entry, "vram_gb": 5000}]),
            "NaN vram": b'{"version": 1, "models": [{"name": "m", "digest": "' + DIGEST.encode() + b'", "vram_gb": NaN}]}',
            "string vram": doc([{**entry, "vram_gb": "1"}]),
            "bool auto_provision": doc([{**entry, "auto_provision": "yes"}]),
            "source not allowed": doc([{"name": "hf.co/org/m", "digest": DIGEST}]),
            "listed twice": doc([{"name": "m", "digest": DIGEST}, {"name": "m:latest", "digest": OTHER}]),
        }
        for why, data in bad.items():
            with self.subTest(why):
                with self.assertRaises(CatalogError):
                    parse_model_catalog(data)

    def test_error_does_not_echo_content(self):
        # SECURITY: messages name the entry by index, not the rejected value (CWE-117)
        with self.assertRaises(CatalogError) as cm:
            parse_model_catalog(doc([{"name": "x\r\nFAKE LOG LINE", "digest": DIGEST}]))
        self.assertNotIn("FAKE", str(cm.exception))


class Load(unittest.TestCase):
    def test_file_checks(self):
        self.assertIsNone(load_model_catalog(""))
        with tempfile.TemporaryDirectory() as d:
            path = write_catalog(d, doc(), 0o644)
            self.assertIsNotNone(load_model_catalog(path).lookup("local:1b"))
            with self.assertRaises(CatalogError):
                load_model_catalog(os.path.join(d, "missing.json"))
            with self.assertRaises(CatalogError):
                load_model_catalog(d)  # a directory
            if sys.platform != "win32":
                # SECURITY: an allow-list others can change is no allow-list (CWE-732)
                for mode in (0o664, 0o646, 0o666):
                    os.chmod(path, mode)
                    with self.assertRaises(CatalogError):
                        load_model_catalog(path)
                # SECURITY: a FIFO at the path is refused without blocking start-up (CWE-400)
                fifo = os.path.join(d, "fifo")
                os.mkfifo(fifo, 0o600)
                with self.assertRaises(CatalogError):
                    load_model_catalog(fifo)
            big = write_catalog(d, doc() + b" " * MAX_CATALOG_FILE_BYTES)
            with self.assertRaises(CatalogError):
                load_model_catalog(big)  # CWE-770

    def test_config(self):
        with tempfile.TemporaryDirectory() as d:
            path = write_catalog(d, doc())
            c = Config.from_env({**ENV, "GATEWAY_MODEL_CATALOG_FILE": path})
            self.assertIsNotNone(c.model_catalog.lookup("local:1b"))
            self.assertIsNone(Config.from_env(ENV).model_catalog)
            bad = write_catalog(d, doc(version=2))
            with self.assertRaises(ConfigError) as cm:
                Config.from_env({**ENV, "GATEWAY_MODEL_CATALOG_FILE": bad})
            self.assertIn("GATEWAY_MODEL_CATALOG_FILE", str(cm.exception))
            with self.assertRaises(ConfigError):
                Config.from_env({**ENV, "GATEWAY_MODEL_CATALOG_FILE": os.path.join(d, "missing.json")})
        # needs attached nodes (Go gateway only): refused, not silently ignored
        with self.assertRaises(ConfigError):
            Config.from_env({**ENV, "GATEWAY_MODEL_AUTO_PROVISION": "true"})


class Routes(unittest.IsolatedAsyncioTestCase):
    """A gateway with a local Ollama (local:1b, digest DIGEST) and the catalog in self.catalog_doc."""

    catalog_doc = doc([{"name": "local:1b", "digest": "sha256:" + DIGEST},
                       {"name": "mock:7b", "digest": DIGEST},
                       {"name": "new:1b", "digest": DIGEST}])
    extra_cfg: dict = {}

    async def asyncSetUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.servers = []
        self.ollama, self.ost = make_ollama()
        osrv = TestServer(self.ollama)
        await osrv.start_server()
        self.servers.append(osrv)
        path = write_catalog(self.tmp.name, self.catalog_doc)
        self.cfg = Config(admin_key=ADMIN, enroll_token=ENROLL, signing_key=SIGN, rebalance_interval_sec=3600,
                          ip_rate_rps=1000, ip_rate_burst=1000, key_rate_rps=1000, key_rate_burst=1000,
                          ollama_url=f"http://127.0.0.1:{osrv.port}", local_vram_gb=8, model_catalog_file=path,
                          **self.extra_cfg)
        app, self.gw = make_app(self.cfg)
        self.client = TestClient(TestServer(app))
        await self.client.start_server()
        await self.gw.refresh_local()

    async def asyncTearDown(self):
        await self.client.close()
        for s in self.servers:
            await s.close()
        self.tmp.cleanup()

    def H(self, k=ADMIN):
        return {"Authorization": "Bearer " + k}

    async def add_node(self, name, models, kind="gpu"):
        app, st = make_mock(name, SIGN.encode(), False, "ok")
        srv = TestServer(app)
        await srv.start_server()
        self.servers.append(srv)
        r = await self.client.post("/v1/nodes/register", headers=self.H(ENROLL), json={
            "name": name, "kind": kind, "vram_gb": 24, "ram_gb": 64, "cpu_cores": 8,
            "endpoint": f"http://127.0.0.1:{srv.port}", "models": models})
        self.assertEqual(r.status, 201, await r.text())
        return st

    async def ids(self):
        r = await self.client.get("/v1/models", headers=self.H())
        self.assertEqual(r.status, 200)
        return [m["id"] for m in (await r.json())["data"]]

    async def chat(self, model):
        return await self.client.post("/v1/chat/completions", headers=self.H(),
                                      json={"model": model, "messages": [{"role": "user", "content": "hi"}]})

    async def code(self, r):
        return (await r.json())["error"]["code"]


class CatalogRoutes(Routes):
    async def test_pinned_model_from_the_local_ollama(self):
        self.assertEqual(await self.ids(), ["local:1b"])
        r = await self.chat("local:1b")
        self.assertEqual(r.status, 200, await r.text())
        r = await self.client.post("/api/show", headers=self.H(), json={"model": "local:1b"})
        self.assertEqual(r.status, 200)
        r = await self.client.get("/v1/models/local:1b", headers=self.H())
        self.assertEqual(r.status, 200)

    async def test_tag_swap_gets_no_work(self):
        # SECURITY: the local Ollama now holds other content under the pinned tag (CWE-345)
        self.ost["models"]["local:1b"] = OTHER
        await self.gw.refresh_local()
        self.assertEqual(await self.ids(), [])
        r = await self.chat("local:1b")
        self.assertEqual(r.status, 503)
        self.assertEqual(await self.code(r), "no_capacity")
        for path, body in (("/api/show", {"model": "local:1b"}),):
            r = await self.client.post(path, headers=self.H(), json=body)
            self.assertEqual(r.status, 404)
        local = next(n for n in self.gw.registry.nodes.values() if n.static)
        self.assertEqual(self.gw.registry.catalog_reason(local, "local:1b"), "node's model digest differs from the catalog")
        # a digest that is not sha256-shaped counts as no digest
        self.ost["models"]["local:1b"] = "sha256:../../etc"
        await self.gw.refresh_local()
        self.assertEqual(self.gw.registry.catalog_reason(local, "local:1b"), "node does not report the model's digest")
        # SECURITY: hex but too short is not a sha256 digest either, so it is dropped, not compared (CWE-20)
        self.ost["models"]["local:1b"] = "sha256:abcd"
        await self.gw.refresh_local()
        self.assertEqual(self.gw.registry.catalog_reason(local, "local:1b"), "node does not report the model's digest")
        # the right content again: routed again
        self.ost["models"]["local:1b"] = DIGEST
        await self.gw.refresh_local()
        self.assertEqual((await self.chat("local:1b")).status, 200)

    async def test_unlisted_model_is_404_everywhere(self):
        await self.add_node("n1", ["other:7b"])
        self.ost["models"]["other:7b"] = DIGEST  # even the local Ollama holding it does not make it servable
        await self.gw.refresh_local()
        self.assertEqual(await self.ids(), ["local:1b"])
        r = await self.chat("other:7b")
        self.assertEqual(r.status, 404)
        self.assertEqual(await self.code(r), "model_not_found")
        r = await self.client.post("/v1/completions", headers=self.H(), json={"model": "other:7b", "prompt": "hi"})
        self.assertEqual(r.status, 404)
        r = await self.client.post("/api/embed", headers=self.H(), json={"model": "other:7b", "input": "hi"})
        self.assertEqual(r.status, 404)
        r = await self.client.post("/api/show", headers=self.H(), json={"model": "other:7b"})
        self.assertEqual(r.status, 404)
        r = await self.client.get("/v1/models/other:7b", headers=self.H())
        self.assertEqual(r.status, 404)

    async def test_http_and_distributed_nodes_cannot_prove_a_digest(self):
        st = await self.add_node("n1", ["mock:7b"])
        await self.add_node("d1", ["mock:7b"], kind="distributed")
        self.assertNotIn("mock:7b", await self.ids())
        r = await self.chat("mock:7b")
        self.assertEqual(r.status, 503)
        self.assertEqual(await self.code(r), "no_capacity")
        r = await self.client.post("/api/embed", headers=self.H(), json={"model": "mock:7b", "input": "hi"})
        self.assertEqual(r.status, 503)
        self.assertEqual((st["calls"], st["embeds"]), ([], []))  # the node was never asked
        n = next(x for x in self.gw.registry.nodes.values() if x.name == "n1")
        self.assertEqual(self.gw.registry.catalog_reason(n, "mock:7b"), "node does not report the model's digest")

    async def test_pull(self):
        user = await self.client.post("/v1/admin/keys", headers=self.H(), json={"name": "u"})
        r = await self.client.post("/api/pull", headers=self.H((await user.json())["key"]), json={"model": "new:1b", "local": True})
        self.assertEqual(r.status, 403)
        r = await self.client.post("/api/pull", headers=self.H(), json={"model": "evil:1b", "local": True})
        self.assertEqual(r.status, 404)
        self.assertEqual(await r.json(), {"error": "model is not in the gateway catalog"})  # Ollama error shape
        self.assertEqual(self.ost["pulls"], [])
        r = await self.client.post("/api/pull", headers=self.H(), json={"model": "new:1b", "local": True, "digest": OTHER})
        self.assertEqual(r.status, 400)
        self.assertEqual(self.ost["pulls"], [])
        # no digest given: the pin is used and checked after the pull
        r = await self.client.post("/api/pull", headers=self.H(), json={"model": "new:1b", "local": True})
        self.assertEqual(r.status, 200, await r.text())
        self.assertEqual((await r.json())["digest"], DIGEST)
        self.assertIn("new:1b", await self.ids())
        # SECURITY: the registry serves other content under the pinned name: deleted again, never routed (CWE-494)
        self.ost["models"].pop("new:1b")
        self.ost["pull_digest"] = OTHER
        r = await self.client.post("/api/pull", headers=self.H(), json={"model": "new:1b", "local": True})
        self.assertEqual(r.status, 502)
        self.assertEqual((await r.json())["results"][0]["error"], "digest_mismatch")
        self.assertNotIn("new:1b", await self.ids())

    async def test_admin_route(self):
        r = await self.client.get("/v1/admin/models/catalog", headers=self.H())
        self.assertEqual(r.status, 200)
        j = await r.json()
        self.assertTrue(j["enabled"])
        self.assertFalse(j["auto_provision"])
        self.assertEqual(j["allowed_sources"], ["registry.ollama.ai"])
        self.assertEqual([m["name"] for m in j["models"]], ["local:1b", "mock:7b", "new:1b"])
        self.assertEqual(j["models"][0]["digest"], "sha256:" + DIGEST)
        self.assertEqual(j["provisioning"], [])
        user = await self.client.post("/v1/admin/keys", headers=self.H(), json={"name": "u"})
        r = await self.client.get("/v1/admin/models/catalog", headers=self.H((await user.json())["key"]))
        self.assertEqual(r.status, 403)  # NIST AC-6: admin only
        r = await self.client.get("/v1/admin/models/catalog")
        self.assertEqual(r.status, 401)


class CatalogSizes(Routes):
    # The catalog says local:1b needs 20 GB: more than the 8 GB local Ollama, so it is not servable.
    catalog_doc = doc([{"name": "local:1b", "digest": DIGEST, "vram_gb": 20}, {"name": "x:1b", "digest": DIGEST, "vram_gb": 20}])
    extra_cfg = {"model_vram_gb": {"x:1b": 1.0}}

    async def test_catalog_size_unless_overridden(self):
        self.ost["models"]["x:1b"] = DIGEST
        await self.gw.refresh_local()
        # GATEWAY_MODEL_VRAM_GB wins over the catalog's size (x:1b), the catalog sizes the rest (local:1b)
        self.assertEqual(await self.ids(), ["x:1b"])
        self.assertEqual(self.gw.cfg.model_vram_gb, {"local:1b": 20.0, "x:1b": 1.0})
        self.assertEqual(self.cfg.model_vram_gb, {"x:1b": 1.0})  # the caller's Config is not changed


class NoCatalog(Routes):
    async def asyncSetUp(self):
        self.extra_cfg = {}
        await super().asyncSetUp()

    async def test_off(self):
        self.gw.registry.model_catalog = None  # the rules are off: routing by name, as before
        await self.add_node("n1", ["mock:7b"])
        self.assertEqual(await self.ids(), ["local:1b", "mock:7b"])
        self.assertEqual((await self.chat("mock:7b")).status, 200)


class NoCatalogAdmin(unittest.IsolatedAsyncioTestCase):
    async def test_admin_route_without_catalog(self):
        app, _ = make_app(Config(admin_key=ADMIN, signing_key=SIGN))
        client = TestClient(TestServer(app))
        await client.start_server()
        try:
            r = await client.get("/v1/admin/models/catalog", headers={"Authorization": "Bearer " + ADMIN})
            self.assertEqual(await r.json(), {"enabled": False, "auto_provision": False, "allowed_sources": [],
                                              "models": [], "provisioning": []})
        finally:
            await client.close()


if __name__ == "__main__":
    unittest.main()
