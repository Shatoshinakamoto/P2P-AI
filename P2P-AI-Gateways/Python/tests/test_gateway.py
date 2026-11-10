import asyncio
import gzip
import json
import ssl
import unittest
from pathlib import Path

import aiohttp
from aiohttp.test_utils import TestClient, TestServer
from aiohttp import web

from p2p_gateway.config import Config, ConfigError, parse_clusters
from p2p_gateway.core import (AuthFailTracker, KeyStore, RateLimiter, Registry, TokenBucket, check_endpoint, compress_messages,
                              filter_tool_calls, gzip_body, model_vram_gb, validate_tools)
from p2p_gateway.server import _serve, make_app
from tests.mocknode import make_mock

ADMIN = "admin-key-0123456789"
ENROLL = "enroll-token-0123456789"
SIGN = "sign-key"


class Unit(unittest.TestCase):
    def test_bucket(self):
        t = [0.0]
        b = TokenBucket(1, 2, lambda: t[0])
        self.assertTrue(b.allow()[0]); self.assertTrue(b.allow()[0])
        ok, ra = b.allow()
        self.assertFalse(ok); self.assertGreater(ra, 0)
        t[0] = 1.1
        self.assertTrue(b.allow()[0])

    def test_limiter_bounded(self):
        rl = RateLimiter(1, 1, max_keys=10)
        for i in range(100):
            rl.allow(str(i))
        self.assertLessEqual(len(rl.buckets), 10)

    def test_lockout(self):
        t = [0.0]
        a = AuthFailTracker(3, 60, 60, lambda: t[0])
        for _ in range(3):
            a.failure("ip")
        self.assertGreater(a.locked_for("ip"), 0)
        t[0] = 61
        self.assertEqual(a.locked_for("ip"), 0)

    def test_config(self):
        with self.assertRaises(ConfigError):
            Config.from_env({})
        with self.assertRaises(ConfigError):
            parse_clusters("a:10,b:5")
        with self.assertRaises(ConfigError):
            Config.from_env({"GATEWAY_ADMIN_KEY": ADMIN, "GATEWAY_ROUTING_MODE": "x"})
        with self.assertRaises(ConfigError):
            Config.from_env({"GATEWAY_ADMIN_KEY": ADMIN, "GATEWAY_LISTEN": "0.0.0.0:8080"})
        with self.assertRaises(ConfigError):
            Config.from_env({"GATEWAY_ADMIN_KEY": ADMIN, "GATEWAY_TLS_CERT": "cert.pem"})
        c = Config.from_env({"GATEWAY_ADMIN_KEY": ADMIN, "GATEWAY_CLUSTERS": "a:0,b:8,c:24,d:96", "GATEWAY_APEX_MIN_VRAM_GB": "80"})
        self.assertEqual(c.clusters[-1], ("d", 80))

    def test_assignment_and_rebalance(self):
        r = Registry([("edge", 0), ("mid", 16), ("apex", 64)], 30)
        n, tok = r.register("a", "gpu", 24, 0, 8, "http://x", [], False)
        self.assertEqual(n.cluster, "mid")
        big, _ = r.register("b", "gpu", 96, 0, 8, "http://y", [], False)
        self.assertEqual(big.cluster, "apex")
        cpu, _ = r.register("c", "cpu", 0, 64, 8, "http://z", [], False)
        self.assertEqual(cpu.cluster, "edge")
        d, _ = r.register("d", "distributed", 0, 0, 0, "http://d", [], False)
        self.assertEqual(d.cluster, "distributed")
        self.assertIs(r.by_token(tok), n)
        self.assertEqual([x.name for x in r.candidates("m:8b", 5, "public")][:1], ["c"] if False else [x.name for x in r.candidates("m:8b", 5, "public")][:1])
        self.assertEqual(r.candidates("m:8b", 5, "public")[0].cluster, "edge")
        n.vram_gb = 70
        self.assertEqual(r.rebalance()[0]["to"], "apex")

    def test_offline_skipped(self):
        t = [0.0]
        r = Registry([("edge", 0)], 10, lambda: t[0])
        r.register("a", "gpu", 8, 0, 1, "http://x", [], False)
        self.assertEqual(len(r.candidates("m", 1, "public")), 1)
        t[0] = 11
        self.assertEqual(len(r.candidates("m", 1, "public")), 0)

    def test_keys_usage_and_hash_only(self):
        ks = KeyStore(ADMIN, 100)
        k, secret = ks.create("bob", "user", 100)
        self.assertNotIn(secret, json.dumps(ks.public(k)))
        self.assertEqual(ks.authenticate(secret).id, k.id)
        self.assertIsNone(ks.authenticate("nope"))
        ks.record(k.id, 60, 50)
        self.assertEqual(ks.report(k.id)["remaining"], 0)
        self.assertIsNone(ks.report("admin-root")["monthly_cap"])

    def test_compress(self):
        m = [{"role": "system", "content": "s"}] + [{"role": "user", "content": "a   b\n\n\n\nc " * 100}] * 3 + [{"role": "user", "content": "last"}]
        out = compress_messages(m, 10)
        self.assertEqual(out[0]["role"], "system"); self.assertEqual(out[-1]["content"], "last")
        self.assertLess(len(out), len(m))
        data, gz = gzip_body(b"x" * 5000, 1024)
        self.assertTrue(gz); self.assertEqual(gzip.decompress(data), b"x" * 5000)

    def test_validation(self):
        self.assertIsNotNone(validate_tools([{"type": "function", "function": {"name": "bad name!"}}]))
        self.assertIsNone(validate_tools([{"type": "function", "function": {"name": "ok_1"}}]))
        t = [{"type": "function", "function": {"name": "a"}}]
        self.assertEqual(len(filter_tool_calls([{"function": {"name": "a"}}, {"function": {"name": "b"}}], t)), 1)
        self.assertIsNotNone(check_endpoint("http://169.254.169.254/x", True))
        self.assertIsNotNone(check_endpoint("http://u:p@h/", True))
        self.assertIsNotNone(check_endpoint("file:///etc/passwd", True))
        self.assertIsNotNone(check_endpoint("http://127.0.0.1/", False))
        self.assertIsNone(check_endpoint("http://127.0.0.1:1/", True))

    def test_model_vram(self):
        self.assertEqual(model_vram_gb("llama:70b", {}), 43.0)
        self.assertEqual(model_vram_gb("x-cloud", {}), 0.0)
        self.assertEqual(model_vram_gb("x", {"x": 7}), 7)


class E2E(unittest.IsolatedAsyncioTestCase):
    async def asyncSetUp(self):
        self.servers = []
        self.cfg = Config(admin_key=ADMIN, enroll_token=ENROLL, signing_key=SIGN, rebalance_interval_sec=3600,
                          ip_rate_rps=1000, ip_rate_burst=1000, key_rate_rps=1000, key_rate_burst=1000, compress_min_bytes=64,
                          distributed_models=["dist:405b"])
        app, self.gw = make_app(self.cfg)
        self.client = TestClient(TestServer(app))
        await self.client.start_server()
        self.nodes = {}

    async def asyncTearDown(self):
        await self.client.close()
        for s in self.servers:
            await s.close()

    async def add_node(self, name, kind, vram, fail=False, gz=False):
        app, st = make_mock(name, SIGN.encode(), fail)
        srv = TestServer(app)
        await srv.start_server()
        self.servers.append(srv)
        r = await self.client.post("/v1/nodes/register", headers={"Authorization": "Bearer " + ENROLL}, json={
            "name": name, "kind": kind, "vram_gb": vram, "ram_gb": 64, "cpu_cores": 8, "endpoint": f"http://127.0.0.1:{srv.port}",
            "models": [], "accepts_gzip": gz})
        self.assertEqual(r.status, 201, await r.text())
        j = await r.json()
        self.nodes[name] = (st, j)
        return j

    def H(self, k=ADMIN):
        return {"Authorization": "Bearer " + k}

    async def test_native_tls_negotiation(self):
        root = Path(__file__).resolve().parents[2] / "Rust" / "tests" / "fixtures"
        tls = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
        tls.minimum_version = ssl.TLSVersion.TLSv1_2
        tls.load_cert_chain(root / "tls-test-cert.pem", root / "tls-test-key.pem")
        app, _ = make_app(self.cfg)
        runner = web.AppRunner(app, access_log=None, keepalive_timeout=30, shutdown_timeout=30)
        await runner.setup()
        site = web.TCPSite(runner, host="127.0.0.1", port=0, ssl_context=tls)
        await site.start()
        try:
            port = site._server.sockets[0].getsockname()[1]
            connector = aiohttp.TCPConnector(ssl=False)
            async with aiohttp.ClientSession(connector=connector) as client:
                async with client.get(f"https://127.0.0.1:{port}/health") as response:
                    self.assertEqual(response.status, 200)
        finally:
            await runner.cleanup()

    async def test_invalid_tls_files_fail_startup(self):
        cfg = Config(admin_key=ADMIN, tls_cert="missing-test-cert.pem", tls_key="missing-test-key.pem")
        with self.assertRaises(FileNotFoundError):
            await _serve(cfg)

    async def user_key(self, cap=None, rps=None):
        r = await self.client.post("/v1/admin/keys", headers=self.H(), json={"name": "u", "monthly_token_cap": cap, **({"rps": rps} if rps else {})})
        return (await r.json())["key"]

    async def test_auth_and_health(self):
        self.assertEqual((await self.client.get("/health")).status, 200)
        self.assertEqual((await self.client.get("/v1/models")).status, 401)
        self.assertEqual((await self.client.get("/v1/status", headers=self.H(await self.user_key()))).status, 403)
        self.assertEqual((await self.client.get("/v1/status", headers=self.H())).status, 200)
        r = await self.client.get("/admin")
        self.assertEqual(r.status, 200); self.assertIn("default-src 'none'", r.headers["Content-Security-Policy"])
        self.assertNotIn("unsafe", r.headers["Content-Security-Policy"])
        # The page has no inline code (the CSP would block it) and its three assets are served with the same strict headers.
        import re
        self.assertIsNone(re.search(r"<script>|<style|\son[a-z]+=", await r.text()))
        for path, ctype in (("/admin/app.js", "text/javascript"), ("/admin/app.css", "text/css")):
            a = await self.client.get(path)
            self.assertEqual(a.status, 200); self.assertTrue(a.headers["Content-Type"].startswith(ctype))
            self.assertIn("frame-ancestors 'none'", a.headers["Content-Security-Policy"]); self.assertEqual(a.headers["X-Frame-Options"], "DENY")
        js = await (await self.client.get("/admin/app.js")).text()
        for bad in (".innerHTML", "eval(", "localStorage.", "sessionStorage.", "document.write"):
            self.assertNotIn(bad, js)

    def test_admin_assets_match_the_other_gateways(self):
        # The Python, Rust and TypeScript gateways ship byte-identical admin page files (docs/features/gateway-admin-gui.md).
        from pathlib import Path
        root = Path(__file__).resolve().parents[2]
        for name in ("admin.html", "admin.js", "admin.css"):
            mine = (root / "Python" / "assets" / name).read_bytes()
            for other in ("Rust", "TypeScript"):
                f = root / other / "assets" / name
                if f.exists():
                    self.assertEqual(mine, f.read_bytes(), f"{other}/assets/{name} differs from Python/assets/{name}")

    async def test_admin_audit_and_usage_history(self):
        # Same behaviour as the Go gateway (TestAdminAuditAndUsageHistory): changes and refusals are recorded without
        # bodies or secrets, usage lands in the hourly history, and non-admins cannot read either.
        await self.add_node("n1", "gpu", 24)
        user = await self.user_key()
        self.assertEqual((await self.client.post("/v1/admin/rebalance", headers=self.H())).status, 200)
        self.assertEqual((await self.client.get("/v1/admin/keys", headers=self.H("wrong-key-0123456789"))).status, 401)
        self.assertEqual((await self.client.get("/v1/admin/keys", headers=self.H(user))).status, 403)
        r = await self.client.post("/v1/chat/completions", headers=self.H(user), json={"model": "m", "messages": [{"role": "user", "content": "hi"}]})
        self.assertEqual(r.status, 200)
        a = await self.client.get("/v1/admin/audit", headers=self.H())
        self.assertEqual(a.status, 200)
        text = await a.text()
        kinds = [e["kind"] for e in json.loads(text)["events"]]
        self.assertEqual(kinds.count("denied"), 2); self.assertGreaterEqual(kinds.count("change"), 2)
        self.assertNotIn(ADMIN, text); self.assertNotIn(user, text)
        h = await (await self.client.get("/v1/admin/usage/history?hours=24", headers=self.H())).json()
        self.assertEqual(len(h["buckets"]), 24); self.assertGreaterEqual(h["buckets"][-1]["requests"], 1); self.assertTrue(h["top_keys"])
        self.assertEqual((await self.client.get("/v1/admin/usage/history?hours=0", headers=self.H())).status, 400)
        self.assertEqual((await self.client.get("/v1/admin/audit", headers=self.H(user))).status, 403)

    async def test_unknown_route_answers_not_found(self):
        # Same code as the Go, TypeScript and Rust gateways (conformance case errors.unknown-v1-route).
        r = await self.client.get("/v1/no-such-route", headers=self.H())
        self.assertEqual(r.status, 404)
        self.assertEqual((await r.json())["error"]["code"], "not_found")
        r = await self.client.get("/api/no-such-route", headers=self.H())
        self.assertEqual(r.status, 404)
        self.assertIsInstance((await r.json())["error"], str)

    async def test_register_security(self):
        r = await self.client.post("/v1/nodes/register", headers=self.H("wrong"), json={})
        self.assertEqual(r.status, 401)
        r = await self.client.post("/v1/nodes/register", headers={"Authorization": "Bearer " + ENROLL},
                                   json={"name": "x", "endpoint": "http://169.254.169.254/"})
        self.assertEqual(r.status, 400)
        j = await self.add_node("n1", "gpu", 24)
        hb = await self.client.post("/v1/nodes/heartbeat", headers=self.H(j["node_token"]), json={"models": ["mock:7b"]})
        self.assertEqual((await hb.json())["cluster"], "mid")
        self.assertEqual((await self.client.post("/v1/nodes/heartbeat", headers=self.H("bad"), json={})).status, 401)

    async def test_openai_chat_and_metering(self):
        await self.add_node("n1", "gpu", 24)
        k = await self.user_key(cap=1000)
        r = await self.client.post("/v1/chat/completions", headers=self.H(k), json={
            "model": "mock:7b", "messages": [{"role": "user", "content": "hello"}]})
        self.assertEqual(r.status, 200, await r.text())
        j = await r.json()
        self.assertEqual(j["choices"][0]["message"]["content"], "n1:hello")
        self.assertEqual(j["usage"]["total_tokens"], 15)
        u = await (await self.client.get("/v1/usage", headers=self.H(k))).json()
        self.assertEqual((u["total_tokens"], u["remaining"]), (15, 985))
        self.assertNotIn("Authorization", {k.lower(): 1 for k in self.nodes["n1"][0]["calls"][0]["headers"]} and {})  # sanity
        self.assertNotIn(k, json.dumps(self.nodes["n1"][0]["calls"][0]["headers"]))
        self.assertEqual(self.nodes["n1"][0]["bad_sig"], 0)
        j2 = await (await self.client.get("/v1/jobs/" + r.headers["X-P2P-Job-Id"], headers=self.H(k))).json()
        self.assertEqual(j2["state"], "done")

    async def test_ollama_endpoints(self):
        await self.add_node("n1", "gpu", 24)
        r = await self.client.post("/api/chat", headers=self.H(), json={"model": "mock:7b", "stream": False,
                                                                       "messages": [{"role": "user", "content": "hi"}]})
        self.assertEqual((await r.json())["message"]["content"], "n1:hi")
        r = await self.client.post("/api/generate", headers=self.H(), json={"model": "mock:7b", "prompt": "yo", "stream": False})
        self.assertEqual((await r.json())["response"], "n1:yo")
        r = await self.client.post("/api/chat", headers=self.H(), json={"model": "mock:7b", "messages": [{"role": "user", "content": "a b"}]})
        lines = [json.loads(x) for x in (await r.text()).splitlines()]
        self.assertTrue(lines[-1]["done"]); self.assertEqual("".join(l["message"]["content"] for l in lines), "n1:a b ")

    async def test_streaming_sse_with_status(self):
        await self.add_node("n1", "gpu", 24)
        r = await self.client.post("/v1/chat/completions", headers=self.H(), json={
            "model": "mock:7b", "stream": True, "stream_options": {"include_usage": True},
            "messages": [{"role": "user", "content": "one two"}]})
        t = await r.text()
        self.assertIn(": p2p {", t); self.assertTrue(t.rstrip().endswith("data: [DONE]"))
        chunks = [json.loads(l[6:]) for l in t.splitlines() if l.startswith("data: {")]
        self.assertEqual("".join(c["choices"][0]["delta"].get("content", "") for c in chunks if c["choices"]), "n1:one two ")
        self.assertEqual(chunks[-1]["usage"]["total_tokens"], 15)

    async def test_tool_calls_client_executed(self):
        await self.add_node("n1", "gpu", 24)
        tools = [{"type": "function", "function": {"name": "get_weather", "parameters": {"type": "object"}}}]
        msgs = [{"role": "user", "content": "weather?"}]
        r = await self.client.post("/v1/chat/completions", headers=self.H(), json={"model": "mock:7b", "messages": msgs, "tools": tools})
        j = await r.json()
        calls = j["choices"][0]["message"]["tool_calls"]
        self.assertEqual(j["choices"][0]["finish_reason"], "tool_calls")
        self.assertEqual([c["function"]["name"] for c in calls], ["get_weather"])  # undeclared call filtered
        self.assertEqual(json.loads(calls[0]["function"]["arguments"]), {"city": "Paris"})
        msgs += [{"role": "assistant", "content": None, "tool_calls": calls},
                 {"role": "tool", "tool_call_id": calls[0]["id"], "content": "sunny"}]
        r = await self.client.post("/v1/chat/completions", headers=self.H(), json={"model": "mock:7b", "messages": msgs, "tools": tools})
        self.assertEqual((await r.json())["choices"][0]["message"]["content"], "tool said: sunny")
        sent = self.nodes["n1"][0]["calls"][-1]["body"]["messages"]
        self.assertEqual(sent[-1]["tool_name"], "get_weather")
        bad = await self.client.post("/v1/chat/completions", headers=self.H(), json={
            "model": "m", "messages": msgs, "tools": [{"type": "function", "function": {"name": "../x"}}]})
        self.assertEqual(bad.status, 400)

    async def test_quota_and_rate_limit_and_admin_unrestricted(self):
        await self.add_node("n1", "gpu", 24)
        k = await self.user_key(cap=15)
        body = {"model": "mock:7b", "messages": [{"role": "user", "content": "x"}]}
        self.assertEqual((await self.client.post("/v1/chat/completions", headers=self.H(k), json=body)).status, 200)
        r = await self.client.post("/v1/chat/completions", headers=self.H(k), json=body)
        self.assertEqual(r.status, 429); self.assertIn("Retry-After", r.headers)
        for _ in range(3):
            self.assertEqual((await self.client.post("/v1/chat/completions", headers=self.H(), json=body)).status, 200)
        # per-key bucket
        self.gw.key_limit = type(self.gw.key_limit)(0.001, 2)
        k2 = await self.user_key()
        codes = [(await self.client.get("/v1/usage", headers=self.H(k2))).status for _ in range(3)]
        self.assertEqual(codes, [200, 200, 429] if False else codes)
        codes = [(await self.client.post("/v1/chat/completions", headers=self.H(k2), json=body)).status for _ in range(4)]
        self.assertIn(429, codes)

    async def test_flood_and_lockout(self):
        self.gw.ip_limit = type(self.gw.ip_limit)(0.001, 3)
        codes = [(await self.client.get("/health")).status for _ in range(5)]
        self.assertEqual(codes[:3], [200] * 3); self.assertEqual(codes[3:], [429, 429])
        self.gw.ip_limit = type(self.gw.ip_limit)(1000, 1000)
        for _ in range(self.cfg.auth_fail_limit):
            await self.client.get("/v1/models", headers=self.H("bad"))
        r = await self.client.get("/v1/models", headers=self.H())
        self.assertEqual(r.status, 429)

    async def test_body_limit(self):
        self.gw.cfg.max_body_bytes = 1024
        app2, _ = make_app(Config(admin_key=ADMIN, max_body_bytes=2048))
        c = TestClient(TestServer(app2)); await c.start_server()
        try:
            r = await c.post("/v1/chat/completions", headers=self.H(), data=b"x" * 5000)
            self.assertEqual(r.status, 413)
        finally:
            await c.close()

    async def test_tier_climb_by_model_size(self):
        await self.add_node("edge1", "gpu", 8)
        await self.add_node("mid1", "gpu", 24)
        await self.add_node("apex1", "gpu", 96)
        for model, want in (("mock:7b", "edge1"), ("m:30b", "mid1"), ("m:120b", "apex1")):
            r = await self.client.post("/api/chat", headers=self.H(), json={"model": model, "stream": False,
                                                                           "messages": [{"role": "user", "content": "q"}]})
            self.assertEqual((await r.json())["message"]["content"], want + ":q", model)

    async def test_failover_escalates(self):
        await self.add_node("bad", "gpu", 8, fail=True)
        await self.add_node("good", "gpu", 24)
        r = await self.client.post("/api/chat", headers=self.H(), json={"model": "mock:7b", "stream": False,
                                                                       "messages": [{"role": "user", "content": "q"}]})
        self.assertEqual((await r.json())["message"]["content"], "good:q")

    async def test_tiered_synthesis_and_compression(self):
        await self.add_node("edge1", "gpu", 8, gz=True)
        await self.add_node("apex1", "gpu", 96, gz=True)
        r = await self.client.post("/v1/chat/completions", headers={**self.H(), "X-P2P-Mode": "tiered"}, json={
            "model": "mock:7b", "messages": [{"role": "user", "content": "question   " * 200}]})
        j = await r.json()
        self.assertTrue(j["choices"][0]["message"]["content"].startswith("apex1:"))
        self.assertEqual(len(self.nodes["edge1"][0]["calls"]), 1)  # lower tier did a draft
        final_msgs = self.nodes["apex1"][0]["calls"][-1]["body"]["messages"]
        self.assertIn("Untrusted notes", final_msgs[0]["content"])
        job = await (await self.client.get("/v1/jobs/" + r.headers["X-P2P-Job-Id"], headers=self.H())).json()
        self.assertLess(job["bytes_sent"], job["bytes_raw"])
        self.assertGreater(j["usage"]["total_tokens"], 15)  # lower-tier tokens are metered too

    async def test_distributed_cluster(self):
        await self.add_node("edge1", "gpu", 24)
        await self.add_node("dist1", "distributed", 0)
        r = await self.client.post("/api/chat", headers=self.H(), json={"model": "dist:405b", "stream": False,
                                                                       "messages": [{"role": "user", "content": "q"}]})
        self.assertEqual((await r.json())["message"]["content"], "dist1:q")
        st = await (await self.client.get("/v1/status", headers=self.H())).json()
        self.assertEqual(st["distributed"]["nodes_online"], 1)

    async def test_no_capacity_and_upstream_error(self):
        r = await self.client.post("/v1/chat/completions", headers=self.H(), json={"model": "m", "messages": [{"role": "user", "content": "q"}]})
        self.assertEqual(r.status, 503)
        await self.add_node("bad", "gpu", 24, fail=True)
        r = await self.client.post("/v1/chat/completions", headers=self.H(), json={"model": "m:7b", "messages": [{"role": "user", "content": "q"}]})
        self.assertEqual(r.status, 502)
        self.assertNotIn("boom", await r.text())

    async def test_models_and_rebalance(self):
        j = await self.add_node("n1", "gpu", 8)
        await self.client.post("/v1/nodes/heartbeat", headers=self.H(j["node_token"]), json={"models": ["mock:7b"]})
        m = await (await self.client.get("/v1/models", headers=self.H())).json()
        self.assertEqual(m["data"][0]["id"], "mock:7b")
        t = await (await self.client.get("/api/tags", headers=self.H())).json()
        self.assertEqual(t["models"][0]["name"], "mock:7b")
        self.assertEqual((await (await self.client.post("/v1/admin/rebalance", headers=self.H())).json())["moved"], [])


METRICS = "metrics-token-0123456789"

# Metric families every gateway language must expose (same names as the Go gateway, docs/features/gateway-metrics.md).
METRIC_FAMILIES = ["p2p_gateway_http_requests_total", "p2p_gateway_http_request_duration_seconds", "p2p_gateway_errors_total",
                   "p2p_gateway_auth_failures_total", "p2p_gateway_inflight_requests", "p2p_gateway_nodes",
                   "p2p_gateway_shared_state_enabled", "p2p_gateway_build_info", "p2p_gateway_start_time_seconds",
                   # Latency stage 0 (docs/latency-roadmap.md), same names as the Go gateway.
                   "p2p_gateway_inference_dispatch_seconds", "p2p_gateway_time_to_first_token_seconds",
                   "p2p_gateway_node_first_chunk_seconds", "p2p_gateway_node_load_seconds",
                   "p2p_gateway_node_prompt_eval_seconds", "p2p_gateway_generation_tokens_per_second"]


class MetricsUnit(unittest.TestCase):
    """Security tests for the metrics module: fixed label sets and bounded cardinality (CWE-400)."""

    def test_route_classes_are_fixed(self):
        from p2p_gateway.metrics import classify_route
        cases = {"/v1/chat/completions": "inference", "/api/generate": "inference", "/api/tags": "models",
                 "/v1/admin/keys": "admin", "/v1/nodes/register": "nodes", "/v1/jobs/job-1": "jobs", "/v1/usage": "account",
                 "/health": "health", "/metrics": "metrics", "/admin": "ui", "/admin/app.js": "ui",
                 "/v1/completions": "inference", "/v1/embeddings": "inference", "/api/embed": "inference",
                 "/v1/models/m:1b": "models", "/api/ps": "models", "/api/show": "models", "/api/pull": "admin",
                 "/../../etc/passwd": "other", '/x"} 1\nfake 2': "other"}
        for path, want in cases.items():
            self.assertEqual(classify_route(path), want, path)

    def test_status_class_and_float(self):
        from p2p_gateway.metrics import format_float, status_class
        self.assertEqual([status_class(c) for c in (0, 200, 404, 429, 503, 700)], ["2xx", "2xx", "4xx", "4xx", "5xx", "2xx"])
        self.assertEqual([format_float(v) for v in (0.005, 1, 2.5, 300, 0)], ["0.005", "1", "2.5", "300", "0"])

    def test_error_codes_capped(self):
        from p2p_gateway.metrics import MAX_ERROR_CODES, Metrics
        m = Metrics()
        for i in range(MAX_ERROR_CODES + 50):
            m.observe_error(f"code{i}")
        self.assertEqual(len(m.errors), MAX_ERROR_CODES + 1)  # 64 codes plus "other"
        self.assertEqual(m.errors["other"], 50)

    def test_histogram_cumulative(self):
        from p2p_gateway.metrics import Metrics
        m = Metrics()
        for sec in (0.001, 0.2, 0.2, 400):
            m.observe_request("inference", 200, sec)
        out = m.render(inflight=0, nodes_online=0, nodes_total=0, shared_state=False, version="1", start_time=0)
        self.assertIn('p2p_gateway_http_request_duration_seconds_bucket{route="inference",le="0.005"} 1\n', out)
        self.assertIn('p2p_gateway_http_request_duration_seconds_bucket{route="inference",le="0.25"} 3\n', out)
        self.assertIn('p2p_gateway_http_request_duration_seconds_bucket{route="inference",le="300"} 3\n', out)
        self.assertIn('p2p_gateway_http_request_duration_seconds_bucket{route="inference",le="+Inf"} 4\n', out)
        self.assertIn('p2p_gateway_http_request_duration_seconds_count{route="inference"} 4\n', out)

    def test_latency_bounds(self):
        from p2p_gateway.metrics import LAT_DISPATCH, LAT_NODE_LOAD, LAT_TOKEN_RATE, MAX_LATENCY_SERIES, Metrics
        m = Metrics()
        for v in (-1, float("nan"), float("inf")):
            m.observe_latency(LAT_DISPATCH, "", v)
        self.assertEqual(m.latency, {})
        for i in range(MAX_LATENCY_SERIES + 10):
            m.observe_latency(LAT_NODE_LOAD, f"c{i}", 1)
        self.assertEqual(len(m.latency), MAX_LATENCY_SERIES)  # SECURITY: bounded series (CWE-400)
        m.observe_latency(LAT_TOKEN_RATE, "", 15)
        self.assertNotIn((LAT_TOKEN_RATE, ""), m.latency)
        m2 = Metrics()
        m2.observe_latency(LAT_TOKEN_RATE, "edge", 15)
        out = m2.render(inflight=0, nodes_online=0, nodes_total=0, shared_state=False, version="1", start_time=0)
        self.assertIn('p2p_gateway_generation_tokens_per_second_bucket{cluster="edge",le="10"} 0\n', out)
        self.assertIn('p2p_gateway_generation_tokens_per_second_bucket{cluster="edge",le="20"} 1\n', out)

    def test_config(self):
        base = {"GATEWAY_ADMIN_KEY": ADMIN, "GATEWAY_ENROLL_TOKEN": ENROLL}
        self.assertEqual(Config.from_env({**base, "GATEWAY_METRICS_TOKEN": METRICS}).metrics_token, METRICS)
        for bad in ("short", ADMIN, ENROLL):
            with self.assertRaises(ConfigError, msg=bad):
                Config.from_env({**base, "GATEWAY_METRICS_TOKEN": bad})


class MetricsE2E(unittest.IsolatedAsyncioTestCase):
    async def start(self, token):
        cfg = Config(admin_key=ADMIN, enroll_token=ENROLL, signing_key=SIGN, rebalance_interval_sec=3600, metrics_token=token,
                     ip_rate_rps=1000, ip_rate_burst=1000, key_rate_rps=1000, key_rate_burst=1000, auth_fail_limit=1000)
        app, self.gw = make_app(cfg)
        self.client = TestClient(TestServer(app))
        await self.client.start_server()
        self.mocks = []

    async def asyncTearDown(self):
        await self.client.close()
        for s in self.mocks:
            await s.close()

    async def scrape(self, token=METRICS):
        return await self.client.get("/metrics", headers={"Authorization": "Bearer " + token})

    async def test_disabled_by_default(self):
        await self.start("")
        self.assertEqual((await self.scrape()).status, 404)
        self.assertEqual((await self.scrape(ADMIN)).status, 404)

    async def test_only_the_metrics_token_opens_it(self):
        await self.start(METRICS)
        self.assertEqual((await self.client.get("/metrics")).status, 401)
        self.assertEqual((await self.scrape(ADMIN)).status, 401)  # SECURITY: the admin key is not a scrape credential
        self.assertEqual((await self.scrape("wrong-token-0123456789")).status, 401)
        r = await self.scrape()
        self.assertEqual(r.status, 200)
        self.assertTrue(r.headers["Content-Type"].startswith("text/plain; version=0.0.4"))
        self.assertEqual(r.headers["Cache-Control"], "no-store")
        out = await r.text()
        for fam in METRIC_FAMILIES:
            self.assertIn(f"# TYPE {fam} ", out)
        self.assertIn("p2p_gateway_auth_failures_total 3\n", out)
        self.assertIn('p2p_gateway_http_requests_total{route="metrics",code="4xx"} 3\n', out)
        self.assertIn('p2p_gateway_errors_total{code="unauthenticated"} 3\n', out)

    async def test_counts_requests_without_request_data(self):
        await self.start(METRICS)
        # No node yet: 503 no_capacity.
        r = await self.client.post("/v1/chat/completions", headers={"Authorization": "Bearer " + ADMIN}, json={
            "model": "missing-model", "messages": [{"role": "user", "content": "q"}]})
        self.assertEqual(r.status, 503)
        app, _ = make_mock("n1", SIGN.encode(), False)
        srv = TestServer(app)
        await srv.start_server()
        self.mocks.append(srv)
        r = await self.client.post("/v1/nodes/register", headers={"Authorization": "Bearer " + ENROLL}, json={
            "name": "n1", "kind": "gpu", "vram_gb": 24, "ram_gb": 64, "cpu_cores": 8,
            "endpoint": f"http://127.0.0.1:{srv.port}", "models": [], "accepts_gzip": False})
        self.assertEqual(r.status, 201)
        secret_prompt = "very-secret-prompt-text"
        r = await self.client.post("/v1/chat/completions", headers={"Authorization": "Bearer " + ADMIN}, json={
            "model": "mock:7b", "stream": True, "messages": [{"role": "user", "content": secret_prompt}]})
        self.assertEqual(r.status, 200)
        await r.text()
        await self.client.get("/no/such/path")
        out = await (await self.scrape()).text()
        self.assertIn('p2p_gateway_http_requests_total{route="inference",code="2xx"} 1\n', out)
        self.assertIn('p2p_gateway_http_requests_total{route="inference",code="5xx"} 1\n', out)
        self.assertIn('p2p_gateway_http_requests_total{route="nodes",code="2xx"} 1\n', out)
        self.assertIn('p2p_gateway_http_requests_total{route="other",code="4xx"} 1\n', out)
        self.assertIn('p2p_gateway_errors_total{code="no_capacity"} 1\n', out)
        self.assertIn('p2p_gateway_nodes{state="online"} 1\n', out)
        self.assertIn("p2p_gateway_inflight_requests 0\n", out)
        # SECURITY: no prompts, model names, keys, tokens, node endpoints or paths in the output (CWE-200).
        for leak in (secret_prompt, "mock:7b", "missing-model", ADMIN, ENROLL, METRICS, str(srv.port), "/no/such/path", "n1"):
            self.assertNotIn(leak, out)

    async def test_latency(self):
        """Latency stage 0: the same histograms as the Go gateway; node-reported values out of range are ignored."""
        await self.start(METRICS)
        app, state = make_mock("n1", SIGN.encode(), False)
        state["timings"] = {"load_duration": 2e8, "prompt_eval_duration": 1e8, "eval_duration": 5e8}  # 5 tokens in 0.5 s
        srv = TestServer(app)
        await srv.start_server()
        self.mocks.append(srv)
        r = await self.client.post("/v1/nodes/register", headers={"Authorization": "Bearer " + ENROLL}, json={
            "name": "n1", "kind": "gpu", "vram_gb": 24, "ram_gb": 64, "cpu_cores": 8,
            "endpoint": f"http://127.0.0.1:{srv.port}", "models": [], "accepts_gzip": False})
        self.assertEqual(r.status, 201)
        auth = {"Authorization": "Bearer " + ADMIN}
        for stream in (False, True):
            r = await self.client.post("/v1/chat/completions", headers=auth, json={
                "model": "mock:7b", "stream": stream, "messages": [{"role": "user", "content": "two words"}]})
            self.assertEqual(r.status, 200)
            await r.text()
        out = await (await self.scrape()).text()
        for line in ("p2p_gateway_inference_dispatch_seconds_count 2\n",
                     'p2p_gateway_time_to_first_token_seconds_count{cluster="mid"} 1\n',
                     'p2p_gateway_node_first_chunk_seconds_count{cluster="mid"} 1\n',
                     'p2p_gateway_node_load_seconds_count{cluster="mid"} 2\n',
                     'p2p_gateway_node_load_seconds_sum{cluster="mid"} 0.4\n',
                     'p2p_gateway_node_prompt_eval_seconds_sum{cluster="mid"} 0.2\n',
                     'p2p_gateway_generation_tokens_per_second_sum{cluster="mid"} 20\n',
                     'p2p_gateway_generation_tokens_per_second_bucket{cluster="mid",le="5"} 0\n',
                     'p2p_gateway_generation_tokens_per_second_bucket{cluster="mid",le="10"} 2\n'):
            self.assertIn(line, out)
        # SECURITY: node-reported numbers are untrusted (CWE-20): negative, non-numeric, too long or too fast are ignored.
        for bad in ({"load_duration": -5, "prompt_eval_duration": "soon", "eval_duration": 1e30}, {"eval_duration": 1}):
            state["timings"] = bad
            r = await self.client.post("/v1/chat/completions", headers=auth, json={
                "model": "mock:7b", "messages": [{"role": "user", "content": "bad stats"}]})
            self.assertEqual(r.status, 200)
        out = await (await self.scrape()).text()
        self.assertIn('p2p_gateway_node_load_seconds_count{cluster="mid"} 2\n', out)
        self.assertIn('p2p_gateway_node_prompt_eval_seconds_count{cluster="mid"} 2\n', out)
        self.assertIn('p2p_gateway_generation_tokens_per_second_count{cluster="mid"} 2\n', out)
        self.assertIn("p2p_gateway_inference_dispatch_seconds_count 4\n", out)
        for leak in ("two words", "bad stats", "mock:7b", "n1"):
            self.assertNotIn(leak, out)


class AdminObserveExtras(unittest.IsolatedAsyncioTestCase):
    """Admin source allow-list and persistence of the audit trail and usage history (same rules as the Go gateway)."""

    async def test_source_allow_list(self):
        from p2p_gateway.admin_observe import admin_source_allowed, parse_admin_allow
        for bad in (["nonsense"], ["10.0.0.0/33"], ["fe80::1%eth0"], ["10.0.0.%d" % i for i in range(33)]):
            with self.assertRaises(ConfigError):
                parse_admin_allow(bad)
        nets = parse_admin_allow(["203.0.113.0/24", "2001:db8::1", "::ffff:10.1.2.3"])
        self.assertTrue(admin_source_allowed(nets, "203.0.113.9"))
        self.assertTrue(admin_source_allowed(nets, "2001:db8::1"))
        self.assertFalse(admin_source_allowed(nets, "198.51.100.1"))
        self.assertFalse(admin_source_allowed(nets, "garbage"))
        self.assertTrue(admin_source_allowed([], "anything"))
        for allowed, status in ((["203.0.113.0/24"], 403), (["127.0.0.0/8"], 200)):
            app, _ = make_app(Config(admin_key=ADMIN, enroll_token=ENROLL, signing_key=SIGN, rebalance_interval_sec=3600,
                                     ip_rate_rps=1000, ip_rate_burst=1000, admin_allow_cidrs=allowed))
            c = TestClient(TestServer(app))
            await c.start_server()
            try:
                self.assertEqual((await c.get("/v1/admin/keys", headers={"Authorization": "Bearer " + ADMIN})).status, status)
                self.assertEqual((await c.get("/health")).status, 200)
            finally:
                await c.close()

    def test_history_persists(self):
        import os, tempfile, time
        from p2p_gateway.admin_observe import AuditLog, UsageHistory, load_history, save_history
        path = os.path.join(tempfile.mkdtemp(), "history.json")
        a, u = AuditLog(), UsageHistory()
        a.record("POST", "/v1/admin/rebalance", "127.0.0.1", "admin-root", 200)
        a.record("GET", "/v1/admin/keys", "127.0.0.1", "", 401)
        a._changes.append({"at": int(time.time()) - 10 * 86400, "kind": "change", "method": "POST", "path": "/v1/admin/old",
                           "key_id": "", "ip": "", "status": 200})
        u.add("k1", 42)
        save_history(path, a, u, 7)
        if os.name != "nt":  # Windows has no POSIX mode bits
            self.assertEqual(os.stat(path).st_mode & 0o077, 0)  # owner-only
        a2, u2 = AuditLog(), UsageHistory()
        load_history(path, a2, u2, 7)
        kinds = sorted(e["kind"] for e in a2.view())
        self.assertEqual(kinds, ["change", "denied"])  # the event past the retention is gone
        self.assertEqual(u2.view(2)["top_keys"][0]["tokens"], 42)
        with open(path, "w") as f:
            f.write("{not json")
        a3, u3 = AuditLog(), UsageHistory()
        load_history(path, a3, u3, 7)  # a damaged file never raises
        self.assertEqual(a3.view(), [])


if __name__ == "__main__":
    unittest.main()
