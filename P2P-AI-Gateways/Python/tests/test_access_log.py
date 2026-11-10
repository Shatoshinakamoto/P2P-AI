"""Tests for the request id header and the access log line (logsetup.py, server.py)."""
import json
import logging
import unittest

from aiohttp.test_utils import TestClient, TestServer

from p2p_gateway.config import Config, ConfigError
from p2p_gateway.logsetup import JsonFormatter
from tests.test_gateway import ADMIN, make_app


class AccessLog(unittest.IsolatedAsyncioTestCase):
    async def asyncSetUp(self):
        cfg = Config(admin_key=ADMIN, rebalance_interval_sec=3600, ip_rate_rps=1000, ip_rate_burst=1000,
                     auth_fail_limit=1000)
        app, self.gw = make_app(cfg)
        self.client = TestClient(TestServer(app))
        await self.client.start_server()

    async def asyncTearDown(self):
        await self.client.close()

    async def test_request_id_header_and_line(self):
        with self.assertLogs("p2p-gateway", level="INFO") as cm:
            r = await self.client.get("/v1/models", headers={"Authorization": "Bearer " + ADMIN,
                                                              "X-Request-Id": "client-1"})
            await r.read()
        rid = r.headers["X-Request-Id"]
        self.assertTrue(rid.startswith("req-") and rid != "client-1")
        rec = [x for x in cm.records if getattr(x, "access", None)][-1]
        a = rec.access
        self.assertEqual((a["request_id"], a["client_request_id"], a["status"], a["route"]), (rid, "client-1", 200, "models"))
        self.assertEqual(a["key_id"], self.gw.keys.authenticate(ADMIN).id)
        self.assertNotIn(ADMIN, json.dumps(JsonFormatter().format(rec)))

    async def test_bad_client_id_dropped_and_denial_logged(self):
        with self.assertLogs("p2p-gateway", level="INFO") as cm:
            r = await self.client.get("/v1/models", headers={"Authorization": "Bearer wrong-key-0123456789",
                                                              "X-Request-Id": "bad id\"{x}"})
            await r.read()
        self.assertEqual(r.status, 401)
        rec = [x for x in cm.records if getattr(x, "access", None)][-1]
        self.assertEqual(rec.levelno, logging.WARNING)
        self.assertNotIn("client_request_id", rec.access)
        self.assertEqual(rec.access["error_code"], "unauthenticated")
        self.assertNotIn("wrong-key", JsonFormatter().format(rec))

    async def test_health_not_logged(self):
        with self.assertLogs("p2p-gateway", level="INFO") as cm:
            logging.getLogger("p2p-gateway").info("marker")
            r = await self.client.get("/health")
            await r.read()
        self.assertFalse([x for x in cm.records if getattr(x, "access", None)])
        self.assertTrue(r.headers["X-Request-Id"].startswith("req-"))


class Config_(unittest.TestCase):
    def test_settings(self):
        env = {"GATEWAY_ADMIN_KEY": "admin-key-0123456789abc"}
        self.assertEqual(Config.from_env(env).log_format, "text")
        self.assertEqual(Config.from_env({**env, "GATEWAY_LOG_FORMAT": "JSON"}).log_format, "json")
        for bad in ({"GATEWAY_LOG_FORMAT": "xml"}, {"GATEWAY_ACCESS_LOG": "maybe"}):
            with self.assertRaises(ConfigError):
                Config.from_env({**env, **bad})
        self.assertFalse(Config.from_env({**env, "GATEWAY_ACCESS_LOG": "false"}).access_log)

    def test_json_line_escapes(self):
        rec = logging.LogRecord("x", logging.INFO, "f", 1, "node attach: %s", ("a\nb\"c",), None)
        out = JsonFormatter().format(rec)
        self.assertEqual(json.loads(out)["msg"], "node attach: a\nb\"c")
        self.assertNotIn("\n", out)


if __name__ == "__main__":
    unittest.main()
