#!/usr/bin/env python3
"""Tests for scripts/latency_baseline.py (latency stage 0 baseline; docs/commands/latency-baseline.md).

Purpose: check the parts a real run depends on without Docker or a model:
  1. the gateway URL allow-list (secrets go only to https or loopback http, CWE-319, CWE-918);
  2. the strict metrics parser (only the six latency families, malformed lines ignored, CWE-20);
  3. the before/after difference and the histogram_quantile interpolation;
  4. a live run against a fake gateway on a loopback port: the throwaway key is created limited to
     the model and always deleted, the secrets never reach stdout, stderr or the JSON output, and a
     run whose required histograms stay empty exits 1.

Inputs: none from outside the repository; the fake gateway binds 127.0.0.1 on an ephemeral port.
Security: test-only secrets are random per run; nothing is written outside a temporary directory.
Dependencies: the standard library only.
Run: python3 -I scripts/test_latency_baseline.py   (or python3 -m pytest -q scripts/test_latency_baseline.py)
"""
from __future__ import annotations

import contextlib
import importlib.util
import io
import json
import os
import secrets
import tempfile
import threading
import unittest
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
spec = importlib.util.spec_from_file_location("latency_baseline", ROOT / "scripts" / "latency_baseline.py")
lb = importlib.util.module_from_spec(spec)
spec.loader.exec_module(lb)

BUCKETS = ("0.005", "0.01", "0.05", "0.1", "0.5", "1", "+Inf")


def histogram(name, labels, counts, total):
    """Prometheus text for one histogram series: counts are cumulative per BUCKETS."""
    lab = ",".join(f'{k}="{v}"' for k, v in labels.items())
    sep = "," if lab else ""
    lines = [f'{name}_bucket{{{lab}{sep}le="{le}"}} {c}' for le, c in zip(BUCKETS, counts)]
    block = f"{{{lab}}}" if lab else ""
    lines += [f"{name}_sum{block} {total}", f"{name}_count{block} {counts[-1]}"]
    return "\n".join(lines)


class FakeGateway(ThreadingHTTPServer):
    """Answers the five routes the baseline uses. `fill` decides whether the run adds samples."""

    def __init__(self, admin, mtoken, fill=True):
        super().__init__(("127.0.0.1", 0), Handler)
        self.admin, self.mtoken, self.fill = admin, mtoken, fill
        self.scrapes, self.created, self.deleted, self.chats = 0, [], [], 0

    def metrics(self):
        self.scrapes += 1
        n = 0 if self.scrapes == 1 or not self.fill else 4
        out = ["# TYPE p2p_gateway_inference_dispatch_seconds histogram",
               histogram("p2p_gateway_inference_dispatch_seconds", {}, [n] * 7, 0.004 * n)]
        for fam in ("time_to_first_token_seconds", "node_first_chunk_seconds", "node_load_seconds"):
            out.append(histogram("p2p_gateway_" + fam, {"cluster": "edge"}, [0, 0, 0, n, n, n, n], 0.2 * n))
        out.append(histogram("p2p_gateway_generation_tokens_per_second", {"cluster": "edge"}, [0] * 6 + [n], 30.0 * n))
        out.append('p2p_gateway_requests_total{route="inference"} 99')  # not a latency family: ignored
        return "\n".join(out) + "\n"


class Handler(BaseHTTPRequestHandler):
    def log_message(self, *args):  # keep test output quiet
        pass

    def _auth(self):
        return self.headers.get("Authorization", "").removeprefix("Bearer ")

    def _send(self, status, body, ctype="application/json"):
        data = body.encode() if isinstance(body, str) else json.dumps(body).encode()
        self.send_response(status)
        self.send_header("Content-Type", ctype)
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def do_GET(self):
        s = self.server
        if self.path == "/metrics" and self._auth() == s.mtoken:
            return self._send(200, s.metrics(), "text/plain")
        self._send(401, {"error": "unauthorized"})

    def do_DELETE(self):
        s = self.server
        if self.path.startswith("/v1/admin/keys/") and self._auth() == s.admin:
            s.deleted.append(self.path.rsplit("/", 1)[1])
            return self._send(200, {"deleted": True})
        self._send(401, {})

    def do_POST(self):
        s = self.server
        body = json.loads(self.rfile.read(int(self.headers.get("Content-Length", "0"))) or b"{}")
        if self.path == "/v1/admin/keys" and self._auth() == s.admin:
            s.created.append(body)
            return self._send(201, {"id": "k123", "key": "user-key-" + "x" * 20})
        if self.path == "/v1/chat/completions" and self._auth() == "user-key-" + "x" * 20:
            s.chats += 1
            if body.get("stream"):
                chunks = [{"choices": [{"delta": {"content": "1 2 3"}}]}, {"choices": [{"delta": {}}]}]
                text = "".join(f"data: {json.dumps(c)}\n\n" for c in chunks) + "data: [DONE]\n\n"
                return self._send(200, text, "text/event-stream")
            return self._send(200, {"choices": [{"message": {"content": "1 2 3"}}]})
        self._send(401, {})


class UrlCheck(unittest.TestCase):
    def test_allowed(self):
        for u in ("http://127.0.0.1:8080", "http://localhost:1", "http://[::1]:80", "https://gw.example.test"):
            lb.check_gateway_url(u)

    def test_refused(self):
        for u in ("http://10.0.0.5:8080", "http://gw.example.test", "ftp://127.0.0.1", "https://u:p@gw.example.test",
                  "http://127.0.0.1:8080/?x=1", "http://127.0.0.1#f", "127.0.0.1:8080", "https://"):
            with self.assertRaises(ValueError, msg=u):
                lb.check_gateway_url(u)


class Parsing(unittest.TestCase):
    def test_only_latency_families_and_strict_lines(self):
        text = "\n".join([
            histogram("p2p_gateway_node_load_seconds", {"cluster": "edge"}, [1, 2, 3, 3, 3, 3, 3], 0.05),
            'p2p_gateway_requests_total{route="x"} 5',
            'p2p_gateway_node_load_seconds_bucket{cluster="ed\\"ge",le="1"} 7',  # escaped quote: refused
            'p2p_gateway_node_load_seconds_sum{cluster="edge"} NaN',
            'p2p_gateway_node_load_seconds_count{cluster="edge"} -1',
            "garbage line",
        ])
        h = lb.parse_metrics(text)
        self.assertEqual(list(h), [("p2p_gateway_node_load_seconds", (("cluster", "edge"),))])
        series = h[("p2p_gateway_node_load_seconds", (("cluster", "edge"),))]
        self.assertEqual(series["count"], 3.0)
        self.assertAlmostEqual(series["sum"], 0.05)
        self.assertEqual(series["buckets"]["0.005"], 1.0)
        self.assertEqual(series["buckets"]["+Inf"], 3.0)

    def test_diff_and_quantile(self):
        key = ("p2p_gateway_node_load_seconds", ())
        before = {key: {"buckets": {"0.1": 2.0, "1": 2.0, "+Inf": 2.0}, "sum": 0.1, "count": 2.0}}
        after = {key: {"buckets": {"0.1": 2.0, "1": 12.0, "+Inf": 12.0}, "sum": 5.1, "count": 12.0}}
        d = lb.diff(after, before)[key]
        self.assertEqual(d["count"], 10.0)
        self.assertAlmostEqual(d["sum"], 5.0)
        # All 10 new samples are in (0.1, 1]: p50 interpolates to the middle of that bucket.
        self.assertAlmostEqual(lb.quantile(0.5, d["buckets"]), 0.55)
        self.assertAlmostEqual(lb.quantile(0.95, d["buckets"]), 0.955)
        self.assertIsNone(lb.quantile(0.5, {"+Inf": 0.0}))
        # Above the last finite bucket: Prometheus returns that bucket's bound.
        self.assertEqual(lb.quantile(0.5, {"1": 0.0, "+Inf": 4.0}), 1.0)
        self.assertEqual(lb.pct([3.0, 1.0, 2.0], 0.5), 2.0)
        self.assertIsNone(lb.pct([], 0.5))


class LiveRun(unittest.TestCase):
    def run_against(self, fill):
        admin, mtoken = secrets.token_urlsafe(24), secrets.token_urlsafe(24)
        srv = FakeGateway(admin, mtoken, fill)
        t = threading.Thread(target=srv.serve_forever, daemon=True)
        t.start()
        out, err = io.StringIO(), io.StringIO()
        with tempfile.TemporaryDirectory() as d:
            path = os.path.join(d, "baseline.json")
            env = {"GATEWAY_ADMIN_KEY": admin, "GATEWAY_METRICS_TOKEN": mtoken}
            old = {k: os.environ.get(k) for k in env}
            os.environ.update(env)
            try:
                with contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
                    code = lb.main(["--gateway", f"http://127.0.0.1:{srv.server_address[1]}",
                                    "--model", "llama3.2:1b", "--requests", "2", "--out", path])
            finally:
                for k, v in old.items():
                    if v is None:
                        os.environ.pop(k, None)
                    else:
                        os.environ[k] = v
                srv.shutdown()
                srv.server_close()
            saved = Path(path).read_text() if os.path.exists(path) else ""
        for text in (out.getvalue(), err.getvalue(), saved):
            self.assertNotIn(admin, text)
            self.assertNotIn(mtoken, text)
        return code, srv, saved

    def test_passing_run(self):
        code, srv, saved = self.run_against(fill=True)
        self.assertEqual(code, 0)
        self.assertEqual(srv.created, [{"name": "latency-baseline", "models": ["llama3.2:1b"]}])
        self.assertEqual(srv.deleted, ["k123"])
        self.assertEqual(srv.chats, 4)  # 2 streamed + 2 non-streamed
        data = json.loads(saved)
        self.assertEqual(data["failed_requests"], 0)
        self.assertEqual(data["client"]["stream_ttft_seconds"]["count"], 2)
        rows = {r["family"]: r for r in data["gateway"]}
        self.assertEqual(rows["p2p_gateway_inference_dispatch_seconds"]["count"], 4)
        self.assertEqual(rows["p2p_gateway_node_load_seconds"]["labels"], {"cluster": "edge"})
        self.assertAlmostEqual(rows["p2p_gateway_generation_tokens_per_second"]["mean"], 30.0)

    def test_empty_histograms_fail_and_key_is_still_deleted(self):
        code, srv, _ = self.run_against(fill=False)
        self.assertEqual(code, 1)
        self.assertEqual(srv.deleted, ["k123"])

    def test_missing_secrets_exit_2(self):
        old = {k: os.environ.pop(k, None) for k in ("GATEWAY_ADMIN_KEY", "GATEWAY_METRICS_TOKEN")}
        try:
            with contextlib.redirect_stderr(io.StringIO()):
                self.assertEqual(lb.main(["--gateway", "http://127.0.0.1:9", "--model", "m"]), 2)
                self.assertEqual(lb.main(["--gateway", "http://10.1.1.1:9", "--model", "m"]), 2)
                self.assertEqual(lb.main(["--gateway", "http://127.0.0.1:9", "--model", "m", "--requests", "0"]), 2)
        finally:
            for k, v in old.items():
                if v is not None:
                    os.environ[k] = v


if __name__ == "__main__":
    unittest.main()
