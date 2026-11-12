#!/usr/bin/env python3
"""Tests for scripts/volunteer_compare.py (the layout comparison harness). Standard library only.

Covers: the error label (HTTP status plus the gateway's error code, "200_no_text"), the error-code filter that keeps
only short lower-case codes from an untrusted answer (CWE-117, CWE-532), the answer-shape summary that copies no
text, the scheduler explanation kept after a no_capacity refusal (trimmed, capped at three), the nearest-rank
percentile, the option range check (exit code 2) and the paced sequential loop against a
local fake gateway: one that answers 429 after a burst, as the real per-key limit does.
The fake gateway is plain HTTP on 127.0.0.1 behind a TLS wrapper with a throwaway certificate made by openssl, so
the harness's certificate check stays on (CWE-295); the test is skipped when openssl is missing.
Run: python3 -I scripts/test_volunteer_compare.py
"""
import importlib.util
import json
import os
import shutil
import ssl
import subprocess
import sys
import tempfile
import threading
import time
import unittest
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path

SCRIPT = Path(__file__).resolve().parent / "volunteer_compare.py"

# Load the script as a module from its absolute path (scripts/ is not a package).
_spec = importlib.util.spec_from_file_location("volunteer_compare", SCRIPT)
vc = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(vc)


class LabelTest(unittest.TestCase):
    def test_error_code_kept_only_when_well_formed(self):
        self.assertEqual(vc.error_code({"error": {"code": "rate_limit_exceeded", "message": "slow down"}}),
                         "rate_limit_exceeded")
        # SECURITY: free text, upper case, spaces, control characters and long values are dropped (CWE-117).
        for bad in ("Bad Code", "no\ncode", "x" * 41, "", 7, None, ["a"], "data-loss"):
            self.assertEqual(vc.error_code({"error": {"code": bad}}), "", bad)
        self.assertEqual(vc.error_code({"error": "not an object"}), "")
        self.assertEqual(vc.error_code({}), "")

    def test_label(self):
        self.assertEqual(vc.label(429, False, "rate_limit_exceeded"), "429 rate_limit_exceeded")
        self.assertEqual(vc.label(503, False, "no_capacity"), "503 no_capacity")
        self.assertEqual(vc.label(503, False), "503")
        self.assertEqual(vc.label(0, False), "0")
        self.assertEqual(vc.label(200, False, "anything"), "200_no_text")

    def test_shape_copies_no_text(self):
        body = {"choices": [{"message": {"content": "secret answer"}, "finish_reason": "stop"}], "id": "x"}
        out = vc.shape(body)
        self.assertNotIn("secret answer", json.dumps(out))
        self.assertEqual(out["content_len"], len("secret answer"))

    def test_percentile(self):
        self.assertIsNone(vc.pct([], 0.5))
        self.assertEqual(vc.pct([1, 2, 3, 4], 0.5), 2)
        self.assertEqual(vc.pct([5], 0.95), 5)


class ExplainTest(unittest.TestCase):
    """explain(): the scheduler's dry-run answer after a no_capacity refusal, trimmed and capped."""

    class _API:
        def __init__(self, body):
            self.body, self.calls = body, []

        def call(self, method, path, key, body=None):
            self.calls.append((method, path, body))
            return 200, self.body

    def setUp(self):
        vc.EXPLAINED.clear()

    def test_keeps_short_fields_and_at_most_three(self):
        api = self._API({"candidates": [], "excluded": [{"node": "n1", "reason": "node is quarantined" + "x" * 500,
                                                         "free_gb": 0.5}] * 6})
        for _ in range(5):
            vc.explain(api, "admin-secret", "m:1b", "warm-up")
        self.assertEqual(len(vc.EXPLAINED), 3)  # CWE-400: capped
        self.assertEqual(len(api.calls), 3)
        self.assertEqual(api.calls[0], ("POST", "/v1/admin/scheduler/explain", {"model": "m:1b"}))
        e = vc.EXPLAINED[0]
        self.assertEqual(e["when"], "warm-up")
        self.assertEqual(len(e["excluded"]), 4)
        self.assertEqual(len(e["excluded"][0]["reason"]), 120)  # long text cut
        self.assertEqual(e["excluded"][0]["free_gb"], 0.5)  # numbers kept as numbers
        # SECURITY: the admin key never reaches the report (CWE-532).
        self.assertNotIn("admin-secret", json.dumps(vc.EXPLAINED))

    def test_odd_answer_shapes_do_not_break_it(self):
        vc.explain(self._API({"candidates": "x", "excluded": None}), "k", "m", "sequential")
        self.assertEqual(vc.EXPLAINED[0]["excluded"], [])


class _Gateway(BaseHTTPRequestHandler):
    """Fake gateway: one attached approved node, one model, keys, and chats behind a per-key token bucket (2 a
    second, burst 4), shaped like the real gateway's per-key limit (5 a second, burst 10) but smaller."""

    rate, burst = 2.0, 4.0
    lock = threading.Lock()
    buckets = {}  # key -> [tokens, last time]

    def log_message(self, *args):  # keep the test output clean
        pass

    def _send(self, status, doc):
        raw = json.dumps(doc).encode()
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(raw)))
        self.end_headers()
        self.wfile.write(raw)

    def do_GET(self):
        if self.path == "/v1/admin/nodes/attached":
            return self._send(200, {"data": [{"peer_id": "a" * 40, "approved": True}]})
        if self.path == "/v1/models":
            return self._send(200, {"data": [{"id": "mock-model:1b"}]})
        return self._send(404, {})

    def do_DELETE(self):
        return self._send(200, {})

    def do_POST(self):
        n = int(self.headers.get("Content-Length") or 0)
        self.rfile.read(n)
        if self.path == "/v1/admin/keys":
            with self.lock:
                kid = "k%d" % len(self.buckets)  # a new key for every request: runs never share a bucket
                self.buckets[kid] = [self.burst, time.monotonic()]
            return self._send(201, {"id": kid, "key": kid})
        if self.path == "/v1/chat/completions":
            key = self.headers.get("Authorization", "").split(" ")[-1]
            now = time.monotonic()
            with self.lock:
                b = self.buckets.get(key)
                if b is None:
                    return self._send(401, {"error": {"code": "unauthenticated"}})
                b[0], b[1] = min(self.burst, b[0] + (now - b[1]) * self.rate), now
                if b[0] < 1:
                    return self._send(429, {"error": {"code": "rate_limit_exceeded", "message": "slow"}})
                b[0] -= 1
            return self._send(200, {"choices": [{"message": {"content": "ready"}, "finish_reason": "stop"}]})
        return self._send(404, {})


@unittest.skipUnless(shutil.which("openssl"), "openssl is needed for the test certificate")
class PacedSequentialTest(unittest.TestCase):
    """The sequential loop keeps under a per-key limit when paced, and labels 429s with their code when not."""

    @classmethod
    def setUpClass(cls):
        cls.tmp = tempfile.mkdtemp()
        key, crt = os.path.join(cls.tmp, "k.pem"), os.path.join(cls.tmp, "c.pem")
        subprocess.run(["openssl", "req", "-x509", "-newkey", "ec", "-pkeyopt", "ec_paramgen_curve:P-256", "-nodes",
                        "-days", "1", "-subj", "/CN=localhost", "-addext", "subjectAltName=IP:127.0.0.1",
                        "-keyout", key, "-out", crt], check=True, capture_output=True)
        cls.ca = crt
        with open(os.path.join(cls.tmp, "admin"), "w") as f:
            f.write("admin-test-key\n")
        cls.srv = ThreadingHTTPServer(("127.0.0.1", 0), _Gateway)
        ctx = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
        ctx.load_cert_chain(crt, key)
        cls.srv.socket = ctx.wrap_socket(cls.srv.socket, server_side=True)
        threading.Thread(target=cls.srv.serve_forever, daemon=True).start()
        cls.url = "https://127.0.0.1:%d" % cls.srv.server_address[1]

    @classmethod
    def tearDownClass(cls):
        cls.srv.shutdown()
        shutil.rmtree(cls.tmp, ignore_errors=True)

    def run_harness(self, interval_ms):
        out = os.path.join(self.tmp, "rep-%d.json" % interval_ms)
        argv = [sys.executable, "-I", str(SCRIPT), "--gateway", self.url, "--ca", self.ca,
                "--admin-key-file", os.path.join(self.tmp, "admin"), "--model", "mock-model:1b", "--layout", "B",
                "--seq", "8", "--seq-interval-ms", str(interval_ms), "--concurrency", "1", "--duration", "0",
                "--wait", "10", "--out", out]
        p = subprocess.run(argv, capture_output=True, text=True, timeout=120)
        self.assertEqual(p.returncode, 0, p.stderr)
        with open(out) as f:
            return json.load(f)

    def test_paced_loop_stays_under_the_limit(self):
        # Three warm-ups leave one token; one start every 600 ms refills 1.2 tokens, more than each chat uses.
        rep = self.run_harness(600)
        self.assertEqual(rep["sequential"]["errors"], {})
        self.assertEqual(rep["sequential"]["n"], 8)

    def test_unpaced_loop_reports_the_limit_with_its_code(self):
        rep = self.run_harness(0)
        self.assertGreater(rep["sequential"]["errors"].get("429 rate_limit_exceeded", 0), 0)


class OptionsTest(unittest.TestCase):
    def test_out_of_range_interval_is_refused(self):
        p = subprocess.run([sys.executable, "-I", str(SCRIPT), "--gateway", "https://127.0.0.1:1", "--ca", "x",
                            "--admin-key-file", "x", "--model", "m", "--layout", "A", "--seq-interval-ms", "10001",
                            "--out", "x"], capture_output=True, text=True, timeout=30)
        self.assertEqual(p.returncode, 2)


if __name__ == "__main__":
    unittest.main()
