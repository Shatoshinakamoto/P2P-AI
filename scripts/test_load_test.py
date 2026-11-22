"""Unit tests for scripts/load_test.py (load and soak test client).

Purpose: cover the 2026-11-22 additions (a partial report rewritten after every window, so a host crash
keeps the figures up to the last window; the Windows idle-sleep request) and the existing trust-boundary
checks (allow-listed target, option ranges) against a tiny local fake gateway.

Security: the fake gateway binds 127.0.0.1 on an ephemeral port and only answers this test; the admin key
is a random test value passed through the environment and must never appear in any output or report.
Dependencies: Python standard library (unittest, http.server, threading, subprocess).
"""
import http.server
import json
import os
import secrets
import subprocess
import sys
import tempfile
import threading
import time
import unittest

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
import load_test


class FakeGateway(http.server.BaseHTTPRequestHandler):
    """Creates and deletes throwaway keys and answers chat completions with a short fixed body."""
    protocol_version = "HTTP/1.1"  # keep-alive, as the client expects

    def _send(self, code, body=b"{}"):
        self.send_response(code)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_POST(self):
        self.rfile.read(int(self.headers.get("Content-Length", "0")))
        if self.path == "/v1/admin/keys":
            self._send(201, json.dumps({"id": "k" + secrets.token_hex(4), "key": "sk-" + secrets.token_hex(16)}).encode())
        elif self.path == "/v1/chat/completions":
            time.sleep(0.01)
            self._send(200, b'{"choices":[{"message":{"content":"ready"}}]}')
        else:
            self._send(404)

    def do_DELETE(self):
        self._send(200)

    def log_message(self, *args):  # keep test output quiet
        pass


class LoadTestTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.srv = http.server.ThreadingHTTPServer(("127.0.0.1", 0), FakeGateway)
        cls.url = f"http://127.0.0.1:{cls.srv.server_address[1]}"
        threading.Thread(target=cls.srv.serve_forever, daemon=True).start()

    @classmethod
    def tearDownClass(cls):
        cls.srv.shutdown()

    def run_cli(self, *args, env_key=True, timeout=60):
        env = {k: v for k, v in os.environ.items() if k in ("PATH", "SYSTEMROOT", "TEMP", "TMP")}
        if env_key:
            env["GATEWAY_ADMIN_KEY"] = self.admin
        return subprocess.Popen([sys.executable, "-I", os.path.join(HERE, "load_test.py"), *args],
                                env=env, stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True)

    def setUp(self):
        self.admin = "adm-" + secrets.token_hex(16)
        self.tmp = tempfile.mkdtemp()
        self.out = os.path.join(self.tmp, "report.json")

    def test_partial_report_during_run_and_final_after(self):
        p = self.run_cli("--gateway", self.url, "--model", "mock-model:1b", "--concurrency", "2",
                         "--duration", "5", "--window", "1", "--rate", "20", "--out", self.out)
        partial = self.out + ".partial"
        seen = None
        deadline = time.monotonic() + 4.5
        while time.monotonic() < deadline:
            if os.path.exists(partial):
                with open(partial, encoding="utf-8") as f:
                    seen = json.load(f)  # never torn: written through os.replace
                if len(seen["windows"]) >= 2:
                    break
            time.sleep(0.2)
        stdout, stderr = p.communicate(timeout=60)
        self.assertEqual(p.returncode, 0, stdout + stderr)
        self.assertIsNotNone(seen, "no partial report was written while the run was going")
        self.assertTrue(seen["partial"])
        self.assertNotIn("verdict", seen)
        self.assertGreater(seen["requests"], 0)
        self.assertIn("window 0 +0s:", stdout)
        with open(self.out, encoding="utf-8") as f:
            final = json.load(f)
        self.assertEqual(final["verdict"], "pass")
        self.assertNotIn("partial", final)
        self.assertFalse(os.path.exists(partial), "the final report must replace the partial one")
        # SECURITY: the admin key never reaches stdout, stderr or either report (CWE-532).
        for text in (stdout, stderr, json.dumps(final), json.dumps(seen)):
            self.assertNotIn(self.admin, text)
        self.assertEqual([n for n in os.listdir(self.tmp) if n.endswith(".tmp")], [], "temp files left behind")

    def test_refuses_remote_plain_http(self):
        p = self.run_cli("--gateway", "http://203.0.113.5:8080", "--model", "m", "--duration", "1")
        _, err = p.communicate(timeout=30)
        self.assertEqual(p.returncode, 2, err)

    def test_refuses_out_of_range_window_and_bad_model(self):
        for args in (["--window", "0"], ["--window", "3601"], ["--model", "m;rm -rf /"]):
            base = ["--gateway", self.url, "--model", "m", "--duration", "1"]
            p = self.run_cli(*(base + args))
            _, err = p.communicate(timeout=30)
            self.assertEqual(p.returncode, 2, f"{args}: {err}")

    def test_missing_admin_key(self):
        p = self.run_cli("--gateway", self.url, "--model", "m", "--duration", "1", env_key=False)
        _, err = p.communicate(timeout=30)
        self.assertEqual(p.returncode, 2, err)

    def test_write_json_atomic_replaces_and_cleans_up(self):
        path = os.path.join(self.tmp, "r.json")
        load_test.write_json_atomic(path, {"a": 1})
        load_test.write_json_atomic(path, {"a": 2})
        with open(path, encoding="utf-8") as f:
            self.assertEqual(json.load(f), {"a": 2})
        self.assertEqual(sorted(os.listdir(self.tmp)), ["r.json"])

    def test_keep_awake_is_harmless_here(self):
        load_test.keep_awake()  # a no-op off Windows; must never raise


if __name__ == "__main__":
    unittest.main()
