"""Tests for the model catalog, completions, embeddings, show, ps and pull routes (p2p_gateway/api_routes.py).

The same behaviour as the Go gateway's api_routes_test.go. Security cases covered:
  - per-key model allow-list: a refused model is missing from every list and answers 404, like an unknown one
    (OWASP API5, CWE-639, CWE-204); invalid lists are refused at creation and skipped when loaded (fail closed);
  - stale or failing nodes leave the catalog at once (routing would not use them);
  - embeddings: node calls are HMAC-signed, node vectors are validated, bounded inputs (CWE-20, CWE-345, CWE-770);
  - /api/show never returns modelfile or license (CWE-200);
  - /api/pull: admin only, one at a time, a digest mismatch deletes the model again (NIST AC-6, CWE-494).
Run: python -m unittest discover -s . -t . -p "test_*.py"
"""
import base64
import json
import os
import struct
import tempfile
import unittest

from aiohttp import web
from aiohttp.test_utils import TestClient, TestServer

from p2p_gateway.config import Config
from p2p_gateway.core import ApiKey, KeyStore, may_use, valid_model_scope
from p2p_gateway.server import make_app
from tests.mocknode import make_mock

ADMIN = "admin-key-0123456789"
ENROLL = "enroll-token-0123456789"
SIGN = "sign-key"
DIGEST = "a" * 64


def make_ollama():
    """A local Ollama stand-in for the gateway's static node: tags with digests, show, pull, delete, embed, chat."""
    st = {"models": {"local:1b": DIGEST}, "pulls": [], "deletes": [], "pull_digest": DIGEST}

    async def tags(request):
        if st.get("tags_fail"):
            return web.Response(status=500)
        return web.json_response({"models": [{"name": n, "model": n, "digest": d} for n, d in st["models"].items()]})

    async def show(request):
        b = await request.json()
        if b.get("model") not in st["models"]:
            return web.json_response({"error": "not found"}, status=404)
        return web.json_response({"modelfile": "FROM /root/.ollama/models/blobs/sha256-secret", "license": "LICENSE TEXT",
                                  "parameters": "stop <eos>", "template": "{{ .Prompt }}",
                                  "details": {"family": "llama", "parameter_size": "1B"},
                                  "model_info": {"general.architecture": "llama"}, "capabilities": ["completion"]})

    async def pull(request):
        b = await request.json()
        st["pulls"].append(b)
        st["models"][b["model"]] = st["pull_digest"]
        return web.json_response({"status": "success"})

    async def delete(request):
        b = await request.json()
        st["deletes"].append(b["model"])
        if st.get("delete_fails"):
            return web.Response(status=500)
        st["models"].pop(b["model"], None)
        return web.Response()

    async def chat(request):
        b = await request.json()
        return web.json_response({"model": b["model"], "message": {"role": "assistant", "content": "local"}, "done": True,
                                  "prompt_eval_count": 1, "eval_count": 1})

    app = web.Application()
    app.router.add_get("/api/tags", tags)
    app.router.add_post("/api/show", show)
    app.router.add_post("/api/pull", pull)
    app.router.add_delete("/api/delete", delete)
    app.router.add_post("/api/chat", chat)
    return app, st


class Routes(unittest.IsolatedAsyncioTestCase):
    async def asyncSetUp(self):
        self.servers = []
        self.ollama, self.ost = make_ollama()
        osrv = TestServer(self.ollama)
        await osrv.start_server()
        self.servers.append(osrv)
        self.cfg = Config(admin_key=ADMIN, enroll_token=ENROLL, signing_key=SIGN, rebalance_interval_sec=3600,
                          ip_rate_rps=1000, ip_rate_burst=1000, key_rate_rps=1000, key_rate_burst=1000, compress_min_bytes=64,
                          ollama_url=f"http://127.0.0.1:{osrv.port}", local_vram_gb=8)
        app, self.gw = make_app(self.cfg)
        self.client = TestClient(TestServer(app))
        await self.client.start_server()
        await self.gw.refresh_local()

    async def asyncTearDown(self):
        await self.client.close()
        for s in self.servers:
            await s.close()

    def H(self, k=ADMIN):
        return {"Authorization": "Bearer " + k}

    async def add_node(self, name, models, vram=24, embed="ok", fail=False):
        app, st = make_mock(name, SIGN.encode(), fail, embed)
        srv = TestServer(app)
        await srv.start_server()
        self.servers.append(srv)
        r = await self.client.post("/v1/nodes/register", headers=self.H(ENROLL), json={
            "name": name, "kind": "gpu", "vram_gb": vram, "ram_gb": 64, "cpu_cores": 8,
            "endpoint": f"http://127.0.0.1:{srv.port}", "models": models})
        self.assertEqual(r.status, 201, await r.text())
        j = await r.json()
        return st, self.gw.registry.nodes[j["node_id"]]

    async def key(self, models=None, role="user"):
        body = {"name": "u", "role": role, **({"models": models} if models is not None else {})}
        r = await self.client.post("/v1/admin/keys", headers=self.H(), json=body)
        self.assertEqual(r.status, 201, await r.text())
        return await r.json()

    async def ids(self, k=ADMIN):
        r = await self.client.get("/v1/models", headers=self.H(k))
        self.assertEqual(r.status, 200)
        return [m["id"] for m in (await r.json())["data"]]

    # ------------------------------------------------------------ requirements (capability records: Go only)
    async def test_requirements_refused_without_records(self):
        await self.add_node("n1", ["mock:7b"])
        req = {"languages": ["python>=3.12"]}
        for path, body in (("/v1/chat/completions", {"model": "mock:7b", "messages": [{"role": "user", "content": "hi"}]}),
                           ("/api/chat", {"model": "mock:7b", "messages": [{"role": "user", "content": "hi"}], "stream": False}),
                           ("/api/generate", {"model": "mock:7b", "prompt": "hi", "stream": False})):
            r = await self.client.post(path, headers=self.H(), json={**body, "requirements": req})
            self.assertEqual(r.status, 503, path)
            err = (await r.json())["error"]  # OpenAI routes: an object with a code; Ollama routes: the message
            self.assertIn("capability records", err["message"] if isinstance(err, dict) else err, path)
            # null is a plain request, as in the Go gateway
            r = await self.client.post(path, headers=self.H(), json={**body, "requirements": None})
            self.assertEqual(r.status, 200, path + " " + await r.text())
        r = await self.client.get("/v1/models", headers=self.H(), params={"requirements": json.dumps(req)})
        self.assertEqual(r.status, 200)
        self.assertEqual((await r.json())["data"], [])
        self.assertIn("mock:7b", await self.ids())

    # ------------------------------------------------------------ catalog
    async def test_catalog_filtered_by_key(self):
        await self.add_node("n1", ["mock:7b", "big:70b"])  # big:70b needs 43 GB, more than this node has
        self.assertEqual(await self.ids(), ["local:1b", "mock:7b"])
        scoped = await self.key(["mock*"])
        self.assertEqual(scoped["models"], ["mock*"])
        self.assertEqual(await self.ids(scoped["key"]), ["mock:7b"])
        r = await self.client.get("/api/tags", headers=self.H(scoped["key"]))
        self.assertEqual([m["name"] for m in (await r.json())["models"]], ["mock:7b"])
        r = await self.client.get("/v1/models/mock:7b", headers=self.H(scoped["key"]))
        self.assertEqual(r.status, 200)
        self.assertEqual((await r.json())["p2p"]["providers"], 1)
        # SECURITY: a refused model looks exactly like an unknown one (CWE-204)
        for path in ("/v1/models/local:1b", "/v1/models/nope:1b"):
            r = await self.client.get(path, headers=self.H(scoped["key"]))
            self.assertEqual(r.status, 404)
            self.assertEqual((await r.json())["error"]["code"], "model_not_found")
        r = await self.client.post("/v1/chat/completions", headers=self.H(scoped["key"]),
                                   json={"model": "local:1b", "messages": [{"role": "user", "content": "hi"}]})
        self.assertEqual(r.status, 404)
        r = await self.client.post("/api/show", headers=self.H(scoped["key"]), json={"model": "local:1b"})
        self.assertEqual(r.status, 404)
        r = await self.client.get("/v1/models", headers=self.H("wrong"))
        self.assertEqual(r.status, 401)

    async def test_model_scope_validation(self):
        for bad in (["bad model"], "mock:7b", [1], ["x"] * 65, ["\nx"]):
            r = await self.client.post("/v1/admin/keys", headers=self.H(), json={"name": "u", "models": bad})
            self.assertEqual(r.status, 400, bad)
        self.assertIsNone(valid_model_scope(["*", "llama3*", "hf.co/org/x:Q4_K_M"]))
        user = ApiKey("k1", "u", "user", "h", models=["llama3.2:1b"])
        self.assertTrue(may_use(user, "llama3.2:1b"))
        self.assertTrue(may_use(ApiKey("k1", "u", "user", "h", models=["m"]), "m:latest"))
        self.assertFalse(may_use(user, "llama3.2:3b"))
        self.assertTrue(may_use(ApiKey("a", "a", "admin", "h", models=["x"]), "y"))
        self.assertFalse(may_use(None, "x"))

    def test_model_scope_state_file_fails_closed(self):
        with tempfile.TemporaryDirectory() as d:
            path = os.path.join(d, "state.json")
            ks = KeyStore(ADMIN, 1000, path)
            good, good_secret = ks.create("good", models=["mock:7b"])
            bad, bad_secret = ks.create("bad", models=["mock:7b"])
            ks.save()
            with open(path) as f:
                data = json.load(f)
            for k in data["keys"]:
                if k["id"] == bad.id:
                    k["models"] = "not-a-list"
            with open(path, "w") as f:
                json.dump(data, f)
            again = KeyStore(ADMIN, 1000, path)
            self.assertIsNotNone(again.authenticate(good_secret))
            self.assertEqual(again.authenticate(good_secret).models, ["mock:7b"])
            # SECURITY: a malformed allow-list must not turn into "every model"; the key is dropped
            self.assertIsNone(again.authenticate(bad_secret))

    async def test_catalog_stale_node_expiry(self):
        _, n = await self.add_node("n1", ["mock:7b"])
        self.assertIn("mock:7b", await self.ids())
        n.last_seen -= self.cfg.heartbeat_timeout_sec + 1  # missed heartbeats: routing stops using the node
        self.assertNotIn("mock:7b", await self.ids())
        n.last_seen += self.cfg.heartbeat_timeout_sec + 1
        n.failures = 3  # failing node: routing skips it
        self.assertNotIn("mock:7b", await self.ids())
        n.failures = 0
        r = await self.client.get("/api/ps", headers=self.H())
        self.assertIn("mock:7b", [m["name"] for m in (await r.json())["models"]])

    async def test_local_node_recovers(self):
        local = next(n for n in self.gw.registry.nodes.values() if n.static)
        local.failures = 3  # e.g. three timeouts in a row
        self.assertNotIn("local:1b", await self.ids())
        await self.gw.refresh_local()  # the local Ollama answers again: counts as a heartbeat
        self.assertEqual(local.failures, 0)
        self.assertIn("local:1b", await self.ids())

    async def test_catalog_etag(self):
        _, n = await self.add_node("n1", ["mock:7b"])
        r = await self.client.get("/v1/models", headers=self.H())
        tag = r.headers["ETag"]
        self.assertEqual(r.headers["Cache-Control"], "private, no-cache")
        self.assertIn("Authorization", r.headers["Vary"])
        r = await self.client.get("/v1/models", headers={**self.H(), "If-None-Match": tag})
        self.assertEqual(r.status, 304)
        n.models = ["mock:7b", "other:7b"]
        r = await self.client.get("/v1/models", headers={**self.H(), "If-None-Match": tag})
        self.assertEqual(r.status, 200)
        self.assertNotEqual(r.headers["ETag"], tag)

    # ------------------------------------------------------------ show
    async def test_show_local_and_remote(self):
        await self.add_node("n1", ["mock:7b"])
        r = await self.client.post("/api/show", headers=self.H(), json={"model": "local:1b"})
        self.assertEqual(r.status, 200)
        j = await r.json()
        self.assertEqual(j["template"], "{{ .Prompt }}")
        self.assertEqual(j["details"]["family"], "llama")
        # SECURITY: host paths and license text never leave the gateway (CWE-200)
        self.assertNotIn("modelfile", j)
        self.assertNotIn("license", j)
        self.assertNotIn("sha256-secret", json.dumps(j))
        r = await self.client.post("/api/show", headers=self.H(), json={"name": "mock:7b"})
        self.assertEqual(r.status, 200)
        j = await r.json()
        self.assertEqual(j["p2p"]["providers"], 1)
        self.assertEqual(j["details"], {})
        r = await self.client.post("/api/show", headers=self.H(), json={"model": "unknown:1b"})
        self.assertEqual(r.status, 404)
        r = await self.client.post("/api/show", headers=self.H(), json={"model": "bad name"})
        self.assertEqual(r.status, 400)

    # ------------------------------------------------------------ completions
    async def test_completions(self):
        st, _ = await self.add_node("n1", ["mock:7b"])
        user = (await self.key())["key"]
        r = await self.client.post("/v1/completions", headers=self.H(user), json={"model": "mock:7b", "prompt": "hello"})
        self.assertEqual(r.status, 200, await r.text())
        j = await r.json()
        self.assertEqual(j["object"], "text_completion")
        self.assertTrue(j["id"].startswith("cmpl-"))
        self.assertEqual(j["choices"][0]["text"], "n1:hello")
        self.assertEqual(j["choices"][0]["finish_reason"], "stop")
        self.assertEqual(j["usage"], {"prompt_tokens": 10, "completion_tokens": 5, "total_tokens": 15})
        sent = st["calls"][-1]["body"]
        self.assertEqual(sent["messages"], [{"role": "user", "content": "hello"}])
        self.assertEqual(sent["options"]["num_predict"], 16)  # OpenAI's default for this API
        self.assertNotIn("tools", sent)
        r = await self.client.get("/v1/usage", headers=self.H(user))
        self.assertEqual((await r.json())["total_tokens"], 15)

        r = await self.client.post("/v1/completions", headers=self.H(user), json={
            "model": "mock:7b", "prompt": ["one two"], "max_tokens": 5, "stop": ["\n"], "temperature": 0.5,
            "stream": True, "stream_options": {"include_usage": True}})
        self.assertEqual(r.status, 200)
        self.assertTrue(r.headers["Content-Type"].startswith("text/event-stream"))
        raw = await r.text()
        events = [json.loads(line[6:]) for line in raw.split("\n") if line.startswith("data: {")]
        self.assertTrue(raw.rstrip().endswith("data: [DONE]"))
        self.assertTrue(all(e["object"] == "text_completion" for e in events))
        self.assertEqual("".join(e["choices"][0]["text"] for e in events if e["choices"]), "n1:one two ")
        self.assertEqual([e["choices"][0]["finish_reason"] for e in events if e["choices"]][-1], "stop")
        self.assertEqual(events[-1]["usage"]["total_tokens"], 15)
        self.assertEqual(st["calls"][-1]["body"]["options"]["num_predict"], 5)
        self.assertEqual(st["calls"][-1]["body"]["options"]["stop"], ["\n"])

        # SECURITY: options that would change the meaning are refused, not ignored (CWE-20)
        for bad in ({"prompt": "x", "suffix": "y"}, {"prompt": "x", "echo": True}, {"prompt": "x", "logprobs": 2},
                    {"prompt": "x", "n": 2}, {"prompt": "x", "best_of": 3}, {"prompt": ["a", "b"]}, {"prompt": [1, 2]},
                    {"prompt": "x", "max_tokens": 0}, {"prompt": "x", "max_tokens": 1.5}, {"prompt": "x", "stop": ["a"] * 5},
                    {"prompt": "x", "temperature": 3}, {"prompt": "x", "seed": "1"}, {}):
            r = await self.client.post("/v1/completions", headers=self.H(), json={"model": "mock:7b", **bad})
            self.assertEqual(r.status, 400, bad)

    # ------------------------------------------------------------ embeddings
    async def test_embeddings_formats_and_metering(self):
        st, _ = await self.add_node("n1", ["emb:1b"])
        user = (await self.key())["key"]
        r = await self.client.post("/v1/embeddings", headers=self.H(user), json={"model": "emb:1b", "input": ["a", "b"]})
        self.assertEqual(r.status, 200, await r.text())
        j = await r.json()
        self.assertEqual(j["object"], "list")
        self.assertEqual([d["index"] for d in j["data"]], [0, 1])
        self.assertEqual(j["data"][1]["embedding"], [0.5, -1.0, 1.0])
        self.assertEqual(j["usage"], {"prompt_tokens": 7, "total_tokens": 7})
        self.assertEqual(st["bad_sig"], 0)  # SECURITY: the node call was signed (CWE-345)
        self.assertNotIn("Authorization", st["embeds"][-1]["headers"])  # client key never forwarded (CWE-522)
        r = await self.client.post("/v1/embeddings", headers=self.H(user),
                                   json={"model": "emb:1b", "input": "a", "encoding_format": "base64"})
        b64 = (await r.json())["data"][0]["embedding"]
        self.assertEqual(list(struct.unpack("<3f", base64.b64decode(b64))), [0.5, -1.0, 0.0])
        r = await self.client.post("/api/embed", headers=self.H(user),
                                   json={"model": "emb:1b", "input": "a", "truncate": True, "options": {"num_ctx": 512, "x": 1}})
        j = await r.json()
        self.assertEqual(j["embeddings"], [[0.5, -1.0, 0.0]])
        self.assertEqual(st["embeds"][-1]["body"]["options"], {"num_ctx": 512})  # SECURITY: allow-listed option only
        r = await self.client.post("/api/embeddings", headers=self.H(user), json={"model": "emb:1b", "prompt": "a"})
        self.assertEqual((await r.json())["embedding"], [0.5, -1.0, 0.0])
        r = await self.client.get("/v1/usage", headers=self.H(user))
        self.assertEqual((await r.json())["prompt_tokens"], 28)
        for path, bad in (("/v1/embeddings", {"input": []}), ("/v1/embeddings", {"input": ["x"] * 257}),
                          ("/v1/embeddings", {"input": [""]}), ("/v1/embeddings", {"input": "x", "encoding_format": "hex"}),
                          ("/v1/embeddings", {"input": "x", "dimensions": 0}), ("/api/embeddings", {"prompt": ["x"]}),
                          ("/api/embed", {"input": "x", "truncate": "yes"}), ("/v1/embeddings", {"input": [1]})):
            r = await self.client.post(path, headers=self.H(), json={"model": "emb:1b", **bad})
            self.assertEqual(r.status, 400, (path, bad))
        scoped = (await self.key(["other*"]))["key"]
        r = await self.client.post("/v1/embeddings", headers=self.H(scoped), json={"model": "emb:1b", "input": "a"})
        self.assertEqual(r.status, 404)

    async def test_embeddings_failover_and_validation(self):
        # the gpu tier orders nodes by inflight; each case leaves only the nodes under test
        none_st, none_n = await self.add_node("no-embed", ["emb:1b"], embed="none")
        bad_st, bad_n = await self.add_node("bad", ["emb:1b"], embed="bad")
        good_st, good_n = await self.add_node("good", ["emb:1b"], embed="ok")
        r = await self.client.post("/v1/embeddings", headers=self.H(), json={"model": "emb:1b", "input": ["a", "b"]})
        self.assertEqual(r.status, 200, await r.text())
        self.assertEqual(len(good_st["embeds"]), 1)
        self.assertEqual(none_n.failures, 0)  # no embeddings there is not a node failure
        self.assertEqual(bad_n.failures, 1)  # SECURITY: wrong vector count rejected (CWE-20)
        # only nodes that cannot answer: 502
        self.gw.registry.nodes.pop(good_n.id)
        r = await self.client.post("/v1/embeddings", headers=self.H(), json={"model": "emb:1b", "input": ["a", "b"]})
        self.assertEqual(r.status, 502)
        fail_st, fail_n = await self.add_node("fail", ["emb:1b"], embed="fail")
        self.gw.registry.nodes.pop(bad_n.id)
        self.gw.registry.nodes.pop(none_n.id)
        r = await self.client.post("/v1/embeddings", headers=self.H(), json={"model": "emb:1b", "input": "a"})
        self.assertEqual(r.status, 502)
        self.assertEqual(fail_n.failures, 1)
        r = await self.client.post("/v1/embeddings", headers=self.H(), json={"model": "absent:1b", "input": "a"})
        self.assertIn(r.status, (502, 503))

    # ------------------------------------------------------------ pull
    async def test_pull_local(self):
        user = (await self.key())["key"]
        r = await self.client.post("/api/pull", headers=self.H(user), json={"model": "new:1b", "local": True})
        self.assertEqual(r.status, 403)  # SECURITY: admin only (NIST AC-6)
        for bad in ({"model": "new:1b"}, {"model": "bad name", "local": True}, {"model": "new:1b", "local": True, "digest": "xyz"}):
            r = await self.client.post("/api/pull", headers=self.H(), json=bad)
            self.assertEqual(r.status, 400, bad)
        r = await self.client.post("/api/pull", headers=self.H(), json={"model": "new:1b", "peer_ids": ["a" * 40]})
        self.assertEqual(r.status, 404)
        r = await self.client.post("/api/pull", headers=self.H(), json={"name": "new:1b", "local": True, "digest": "sha256:" + DIGEST})
        self.assertEqual(r.status, 200, await r.text())
        j = await r.json()
        self.assertEqual(j["status"], "success")
        self.assertEqual(j["digest"], DIGEST)
        self.assertEqual(self.ost["pulls"][-1], {"model": "new:1b", "stream": False})
        self.assertIn("new:1b", await self.ids())  # catalog refreshed at once
        # SECURITY: content with another digest is deleted again (CWE-494)
        self.ost["pull_digest"] = "b" * 64
        r = await self.client.post("/api/pull", headers=self.H(), json={"model": "evil:1b", "local": True, "digest": DIGEST})
        self.assertEqual(r.status, 502)
        self.assertEqual((await r.json())["results"], [{"target": "local", "ok": False, "error": "digest_mismatch"}])
        self.assertEqual(self.ost["deletes"], ["evil:1b"])
        self.assertNotIn("evil:1b", await self.ids())
        # SECURITY: when the delete fails too, the model is reported and still never routed
        self.ost["delete_fails"] = True
        r = await self.client.post("/api/pull", headers=self.H(), json={"model": "evil2:1b", "local": True, "digest": DIGEST})
        self.assertEqual((await r.json())["results"][0]["error"], "digest_mismatch_not_removed")
        self.assertIn("evil2:1b", self.ost["models"])  # still installed in Ollama
        await self.gw.refresh_local()
        self.assertNotIn("evil2:1b", await self.ids())
        r = await self.client.post("/v1/chat/completions", headers=self.H(),
                                   json={"model": "evil2:1b", "messages": [{"role": "user", "content": "hi"}]})
        self.assertEqual(r.status, 503)
        # SECURITY: a pull whose digest cannot be read back is treated as failed, not trusted (CWE-494)
        self.ost["pull_digest"] = DIGEST
        self.ost["tags_fail"] = True
        r = await self.client.post("/api/pull", headers=self.H(), json={"model": "unv", "local": True, "digest": DIGEST})
        self.assertEqual((await r.json())["results"][0]["error"], "digest_unverified")
        self.ost["tags_fail"] = False
        self.ost["models"]["unv:latest"] = DIGEST  # Ollama stores "unv" as "unv:latest"
        await self.gw.refresh_local()
        after = await self.ids()
        self.assertNotIn("unv", after)
        self.assertNotIn("unv:latest", after)
        # the admin pulls the right content under that name: routed again
        self.ost["pull_digest"] = DIGEST
        r = await self.client.post("/api/pull", headers=self.H(), json={"model": "evil2:1b", "local": True, "digest": DIGEST})
        self.assertEqual(r.status, 200)
        self.assertIn("evil2:1b", await self.ids())
        # SECURITY: one pull at a time (CWE-770)
        self.gw._pulling = True
        r = await self.client.post("/api/pull", headers=self.H(), json={"model": "new:1b", "local": True})
        self.assertEqual(r.status, 409)
        self.assertIn("Retry-After", r.headers)
        self.gw._pulling = False


if __name__ == "__main__":
    unittest.main()
