"""Unit tests for scripts/cpu_bench.py (CPU inference benchmark).

Purpose: check the trust-boundary code (loopback-only URL, allow-listed options) with malicious
inputs, and run the whole call sequence against a tiny local fake Ollama so the script's output
format is covered without a real model.

Security: the fake server binds 127.0.0.1 on an ephemeral port and only answers this test.
Dependencies: Python standard library (unittest, http.server, threading).
"""
import http.server
import json
import os
import sys
import tempfile
import threading
import unittest

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import cpu_bench  # noqa: E402  (imported after the path is set)


class FakeOllama(http.server.BaseHTTPRequestHandler):
    """Answers /api/chat with fixed counters; records each request's options."""
    seen = []

    def do_POST(self):  # noqa: N802 (http.server naming)
        body = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        FakeOllama.seen.append(body)
        if self.path == "/v1/chat/completions":
            out = json.dumps({"choices": [{"message": {"content": "def f(): pass"}}],
                              "timings": {"prompt_n": 1000, "prompt_ms": 5000.0, "predicted_n": 64,
                                          "predicted_ms": 4000.0, "draft_n": 60, "draft_n_accepted": 45}}).encode()
            self.send_response(200)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(out)))
            self.end_headers()
            self.wfile.write(out)
            return
        out = json.dumps({"message": {"content": "def f(): pass"}, "prompt_eval_count": 1000,
                          "prompt_eval_duration": 10_000_000_000, "eval_count": 50,
                          "eval_duration": 5_000_000_000, "load_duration": 0,
                          "total_duration": 15_000_000_000}).encode()
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(out)))
        self.end_headers()
        self.wfile.write(out)

    def log_message(self, *args):  # keep test output quiet
        pass


class Validation(unittest.TestCase):
    def test_url_refuses_non_loopback_and_tricks(self):
        # SECURITY: SSRF-style targets and smuggled credentials are refused (CWE-918).
        for bad in ("http://10.0.0.5:11434", "https://127.0.0.1:11434", "http://user:pw@127.0.0.1:1",
                    "http://example.com", "file:///etc/passwd", "http://127.0.0.1:1/?x=1", "http://[::2]:1"):
            with self.assertRaises(ValueError, msg=bad):
                cpu_bench.loopback_url(bad)
        self.assertEqual(cpu_bench.loopback_url("http://127.0.0.1:11500/"), "http://127.0.0.1:11500")
        self.assertEqual(cpu_bench.loopback_url("http://[::1]:5"), "http://[::1]:5")
        self.assertEqual(cpu_bench.loopback_url("http://localhost:5"), "http://localhost:5")

    def test_options_allow_list_and_ranges(self):
        self.assertEqual(cpu_bench.parse_options('{"num_thread": 12, "num_gpu": 0}'), {"num_thread": 12, "num_gpu": 0})
        self.assertEqual(cpu_bench.parse_options('num_thread=12, num_gpu=0'), {"num_thread": 12, "num_gpu": 0})
        for bad in ('{"use_mmap": false}', '{"num_thread": 0}', '{"num_thread": "12"}', '{"num_ctx": 1e9}',
                    '{"num_gpu": true}', '[1]', 'not json', 'num_thread=-1', 'num_thread=1e3',
                    'num_thread=', 'use_mmap=0', 'num_thread=99999999'):
            with self.assertRaises(ValueError, msg=bad):
                cpu_bench.parse_options(bad)

    def test_prompt_is_deterministic(self):
        a, b = cpu_bench.build_prompt(3000, "x"), cpu_bench.build_prompt(3000, "x")
        self.assertEqual(a, b)
        self.assertNotEqual(a, cpu_bench.build_prompt(3000, "y"))
        self.assertTrue(a.endswith(cpu_bench.TASK))


class EndToEnd(unittest.TestCase):
    def test_sequence_and_output(self):
        srv = http.server.ThreadingHTTPServer(("127.0.0.1", 0), FakeOllama)
        threading.Thread(target=srv.serve_forever, daemon=True).start()
        FakeOllama.seen = []
        try:
            with tempfile.TemporaryDirectory() as d:
                out = os.path.join(d, "r.jsonl")
                rc = cpu_bench.main(["--url", f"http://127.0.0.1:{srv.server_port}", "--label", "t",
                                     "--repeats", "1", "--parallel", "2", "--options", '{"num_thread": 8}',
                                     "--out", out])
                self.assertEqual(rc, 0)
                with open(out, encoding="utf-8") as f:
                    recs = [json.loads(line) for line in f]
        finally:
            srv.shutdown()
            srv.server_close()
        kinds = [r["kind"] for r in recs]
        self.assertEqual(kinds, ["warm", "cold", "prefix", "par2", "par2", "par2-aggregate"])
        self.assertEqual(recs[1]["prefill_tps"], 100.0)
        self.assertEqual(recs[1]["decode_tps"], 10.0)
        # Privacy: the answer text is never written out.
        self.assertTrue(all("_reply" not in r and "message" not in r for r in recs))
        # The tuning option reached every request; temperature 0 and a fixed seed are always set.
        self.assertTrue(all(b["options"]["num_thread"] == 8 and b["options"]["temperature"] == 0
                            and b["options"]["seed"] == 1 for b in FakeOllama.seen))
        # The prefix call repeats the first conversation and adds the assistant answer and one turn.
        prefix = FakeOllama.seen[2]["messages"]
        self.assertEqual(prefix[0], FakeOllama.seen[1]["messages"][0])
        self.assertEqual([m["role"] for m in prefix], ["user", "assistant", "user"])

    def test_llamacpp_api_maps_timings_and_draft_counts(self):
        srv = http.server.ThreadingHTTPServer(("127.0.0.1", 0), FakeOllama)
        threading.Thread(target=srv.serve_forever, daemon=True).start()
        FakeOllama.seen = []
        try:
            with tempfile.TemporaryDirectory() as d:
                out = os.path.join(d, "r.jsonl")
                rc = cpu_bench.main(["--url", f"http://127.0.0.1:{srv.server_port}", "--api", "llamacpp",
                                     "--repeats", "1", "--out", out])
                with open(out, encoding="utf-8") as f:
                    recs = [json.loads(line) for line in f]
        finally:
            srv.shutdown()
            srv.server_close()
        self.assertEqual(rc, 0)
        cold = recs[1]
        self.assertEqual((cold["prefill_tps"], cold["decode_tps"]), (200.0, 16.0))
        self.assertEqual((cold["draft_n"], cold["draft_n_accepted"]), (60, 45))
        self.assertEqual(len(cold["reply_sha256"]), 64)
        self.assertTrue(all(b["temperature"] == 0 and b["seed"] == 1 for b in FakeOllama.seen))
        # Ollama request options make no sense for llama-server and are refused.
        self.assertEqual(cpu_bench.main(["--api", "llamacpp", "--options", "num_thread=4"]), 2)

    def test_failed_call_exits_1(self):
        rc = cpu_bench.main(["--url", "http://127.0.0.1:9", "--timeout", "2"])
        self.assertEqual(rc, 1)

    def test_bad_args_exit_2(self):
        self.assertEqual(cpu_bench.main(["--gen", "0"]), 2)


if __name__ == "__main__":
    unittest.main()
