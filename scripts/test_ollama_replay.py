"""Tests for deploy/ollama_replay.py (record and replay proxy for eval stacks).

Covers: record then replay gives the same bytes without the upstream; replay mode refuses an unrecorded call
with 503 and never forwards it; hybrid forwards and records misses; volatile text (job folders, ids,
timestamps, test durations) does not change the key while real changes do; model-free calls always pass
through; blocked routes, bad bodies and bad configuration are refused; recording files are hex-named, 0600
and inside the store. Fake upstream on 127.0.0.1 only.
Dependencies: Python standard library.
"""
import http.client
import json
import os
import stat
import sys
import tempfile
import threading
import unittest
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "deploy"))
import ollama_replay as orp  # noqa: E402

SEEN = []
STREAM = b'{"message":{"content":"def add"},"done":false}\n{"message":{"content":"(a, b)"},"done":true,"eval_count":2}\n'


class Fake(BaseHTTPRequestHandler):
    """Stands in for Ollama: records each call and answers with a fixed two-chunk stream."""
    protocol_version = "HTTP/1.0"

    def log_message(self, *a):
        pass

    def _go(self):
        n = int(self.headers.get("Content-Length") or 0)
        SEEN.append((self.command, self.path, self.rfile.read(n) if n else b""))
        self.send_response(200)
        self.send_header("Content-Type", "application/x-ndjson")
        self.end_headers()
        self.wfile.write(STREAM)

    do_GET = do_POST = _go


def serve(handler):
    s = ThreadingHTTPServer(("127.0.0.1", 0), handler)
    s.daemon_threads = True
    threading.Thread(target=s.serve_forever, daemon=True).start()
    return s


def chat(content, model="qwen2.5-coder:7b", **extra):
    body = {"model": model, "messages": [{"role": "user", "content": content}], "stream": True,
            "options": {"temperature": 0, "seed": 1}}
    body.update(extra)
    return body


class ReplayTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.up = serve(Fake)

    @classmethod
    def tearDownClass(cls):
        cls.up.shutdown()
        cls.up.server_close()

    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        SEEN.clear()

    def proxy(self, mode, **env):
        base = {"REPLAY_MODE": mode, "REPLAY_UPSTREAM": "http://127.0.0.1:%d" % self.up.server_address[1],
                "REPLAY_LISTEN": "127.0.0.1:0", "REPLAY_DIR": self.tmp.name}
        base.update({k: str(v) for k, v in env.items()})
        cfg = orp.Config(base)
        srv = serve(orp.make_handler(cfg, orp.Store(cfg.dir), orp.Stats()))
        self.addCleanup(srv.server_close)
        self.addCleanup(srv.shutdown)
        return srv.server_address[1]

    def call(self, port, method, path, body=None, raw=None):
        c = http.client.HTTPConnection("127.0.0.1", port, timeout=10)
        data = raw if raw is not None else (json.dumps(body).encode() if body is not None else None)
        c.request(method, path, body=data, headers={"Content-Type": "application/json"} if data is not None else {})
        r = c.getresponse()
        out = (r.status, r.read(), r.getheader("Content-Type"))
        c.close()
        return out

    def test_record_then_replay_without_upstream(self):
        port = self.proxy("record")
        status, body, ctype = self.call(port, "POST", "/api/chat", chat("fix calc.py"))
        self.assertEqual((status, body, ctype), (200, STREAM, "application/x-ndjson"))
        self.assertEqual(len(SEEN), 1)
        SEEN.clear()
        port = self.proxy("replay")
        status, body, ctype = self.call(port, "POST", "/api/chat", chat("fix calc.py", keep_alive=-1))
        self.assertEqual((status, body, ctype), (200, STREAM, "application/x-ndjson"))
        self.assertEqual(SEEN, [])  # answered from the recording, the model was not asked

    def test_replay_miss_is_refused_and_never_forwarded(self):
        port = self.proxy("replay")
        status, body, _ = self.call(port, "POST", "/api/chat", chat("never recorded"))
        self.assertEqual((status, json.loads(body)), (503, {"error": "replay miss"}))
        self.assertEqual(SEEN, [])

    def test_hybrid_forwards_and_records_misses(self):
        port = self.proxy("hybrid")
        self.assertEqual(self.call(port, "POST", "/api/chat", chat("a"))[0], 200)
        self.assertEqual(self.call(port, "POST", "/api/chat", chat("a"))[0], 200)
        self.assertEqual(len(SEEN), 1)  # second call was a hit

    def test_volatile_text_does_not_change_the_key(self):
        a = chat("tests failed in /work/job-2869773252/test_x.py at 2026-11-14T19:39:00Z; Ran 3 tests in 0.001s; "
                 "run run_fc40ac10f6126289dc398453d47fcd09 id 123e4567-e89b-12d3-a456-426614174000 /tmp/tmpab12")
        b = chat("tests failed in /work/job-3140687837/test_x.py at 2026-11-15T01:02:03.5+00:00; Ran 3 tests in 0.250s; "
                 "run run_0123456789abcdef0123456789abcdef id 00000000-1111-2222-3333-444444444444 /tmp/tmpzz99")
        self.assertEqual(orp.request_key("/api/chat", a), orp.request_key("/api/chat", b))
        # Off: the raw bytes decide.
        self.assertNotEqual(orp.request_key("/api/chat", a, False), orp.request_key("/api/chat", b, False))
        # Real differences change the key: text, model, temperature, tools, stream; keep_alive does not.
        k = orp.request_key("/api/chat", chat("x"))
        self.assertNotEqual(k, orp.request_key("/api/chat", chat("y")))
        self.assertNotEqual(k, orp.request_key("/api/chat", chat("x", model="qwen2.5:3b")))
        self.assertNotEqual(k, orp.request_key("/api/chat", chat("x", options={"temperature": 0.7, "seed": 1})))
        self.assertNotEqual(k, orp.request_key("/api/chat", chat("x", tools=[{"type": "function"}])))
        self.assertNotEqual(k, orp.request_key("/api/chat", chat("x", stream=False)))
        self.assertNotEqual(k, orp.request_key("/api/generate", chat("x")))
        self.assertEqual(k, orp.request_key("/api/chat", chat("x", keep_alive="2h")))

    def test_model_free_calls_pass_through_in_replay_mode(self):
        port = self.proxy("replay")
        for method, path, body in (("GET", "/api/tags", None), ("GET", "/api/version", None),
                                   ("POST", "/api/show", {"model": "m"}),
                                   ("POST", "/api/generate", {"model": "m", "prompt": "", "keep_alive": -1}),
                                   ("POST", "/api/embed", {"model": "m", "input": "x"})):
            self.assertEqual(self.call(port, method, path, body)[0], 200, path)
        self.assertEqual(len(SEEN), 5)

    def test_refusals(self):
        port = self.proxy("record")
        for method, path in (("POST", "/api/pull"), ("POST", "/api/delete"), ("GET", "/v1/models"), ("PUT", "/api/chat")):
            self.assertEqual(self.call(port, method, path, {"model": "m"})[0], 403, path)
        for raw in (b"not json", b"[1]"):
            self.assertEqual(self.call(port, "POST", "/api/chat", raw=raw)[0], 400)
        self.assertEqual(SEEN, [])
        for env in ({"REPLAY_MODE": "on"}, {"REPLAY_MODE": "record", "REPLAY_UPSTREAM": "https://ollama:11434"},
                    {"REPLAY_MODE": "record", "REPLAY_UPSTREAM": "http://u:p@ollama:1"},
                    {"REPLAY_MODE": "record", "REPLAY_UPSTREAM": "http://ollama:11434/x"},
                    {"REPLAY_MODE": "record", "REPLAY_NORMALIZE": "yes"}):
            with self.assertRaises(ValueError):
                orp.Config(env)

    def test_files_are_hex_named_private_and_inside_the_store(self):
        port = self.proxy("record")
        self.call(port, "POST", "/api/chat", chat("../../etc/passwd"))
        files = [os.path.join(d, f) for d, _, fs in os.walk(self.tmp.name) for f in fs]
        self.assertEqual(len(files), 1)
        name = os.path.basename(files[0])
        self.assertRegex(name, r"^[0-9a-f]{64}\.json$")
        self.assertTrue(os.path.realpath(files[0]).startswith(os.path.realpath(self.tmp.name) + os.sep))
        if os.name == "posix":
            self.assertEqual(stat.S_IMODE(os.stat(files[0]).st_mode), 0o600)
        store = orp.Store(self.tmp.name)
        with self.assertRaises(ValueError):
            store._file("../x")  # SECURITY: a non-hex key never becomes a path (CWE-22)
        self.assertIsNone(store.get("../x", 1024))
        # A damaged recording is a miss, not a crash.
        with open(files[0], "w", encoding="utf-8") as f:
            f.write("{broken")
        self.assertIsNone(store.get(name[:-5], 1 << 20))


if __name__ == "__main__":
    unittest.main()
