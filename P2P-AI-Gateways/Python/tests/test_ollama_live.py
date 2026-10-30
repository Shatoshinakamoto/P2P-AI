"""Live test against a real local Ollama. Opt-in: set GATEWAY_TEST_OLLAMA_MODEL (e.g. granite4:3b)."""
import json
import os
import unittest

from aiohttp.test_utils import TestClient, TestServer

from p2p_gateway.config import Config
from p2p_gateway.server import make_app

MODEL = os.environ.get("GATEWAY_TEST_OLLAMA_MODEL")
URL = os.environ.get("GATEWAY_TEST_OLLAMA_URL", "http://localhost:11434")
H = {"Authorization": "Bearer admin-key-0123456789"}


@unittest.skipUnless(MODEL, "set GATEWAY_TEST_OLLAMA_MODEL to run")
class Live(unittest.IsolatedAsyncioTestCase):
    async def asyncSetUp(self):
        app, self.gw = make_app(Config(admin_key="admin-key-0123456789", ollama_url=URL, ip_rate_rps=1000, ip_rate_burst=1000,
                                       node_timeout_sec=300))
        self.c = TestClient(TestServer(app))
        await self.c.start_server()
        await self.gw.refresh_local()

    async def asyncTearDown(self):
        await self.c.close()

    async def test_chat_stream_and_nonstream(self):
        body = {"model": MODEL, "messages": [{"role": "user", "content": "Reply with the single word: pong"}], "max_tokens": 32}
        r = await self.c.post("/v1/chat/completions", headers=H, json=body)
        j = await r.json()
        self.assertEqual(r.status, 200, j)
        self.assertTrue(j["usage"]["completion_tokens"] > 0)
        r = await self.c.post("/api/chat", headers=H, json={**body, "stream": True, "options": {"num_predict": 32}})
        lines = [json.loads(x) for x in (await r.text()).splitlines()]
        self.assertTrue(lines[-1]["done"])
        r = await self.c.post("/v1/chat/completions", headers=H, json={**body, "stream": True})
        self.assertIn("data: [DONE]", await r.text())
        self.assertIn(MODEL, [m["id"] for m in (await (await self.c.get("/v1/models", headers=H)).json())["data"]])


if __name__ == "__main__":
    unittest.main()
