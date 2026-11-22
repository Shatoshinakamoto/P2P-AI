"""Tests for deploy/ollama_guard.py: blocked paths never reach the upstream, bodies are rewritten safely."""
import http.client
import json
import os
import sys
import threading
import unittest
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "deploy"))
import ollama_guard as og  # noqa: E402

SEEN = []


class Fake(BaseHTTPRequestHandler):
    """Stands in for the host Ollama: records what reaches it."""
    protocol_version = "HTTP/1.0"

    def log_message(self, *a):
        pass

    def _go(self):
        n = int(self.headers.get("Content-Length") or 0)
        SEEN.append((self.command, self.path, dict(self.headers), self.rfile.read(n) if n else b""))
        self.send_response(200)
        self.send_header("Content-Type", "application/x-ndjson")
        self.send_header("X-Secret-Host-Detail", "leak")
        self.end_headers()
        self.wfile.write(b'{"message":{"content":"hi"},"done":false}\n{"done":true}\n')

    do_GET = do_POST = do_DELETE = _go


class SlowChat(Fake):
    """Like Fake, but a chat call holds its connection for a moment (a model generating)."""

    def do_POST(self):
        import time
        time.sleep(1.0)
        self._go()


def start(handler, port=0):
    s = ThreadingHTTPServer(("127.0.0.1", port), handler)
    threading.Thread(target=s.serve_forever, daemon=True).start()
    return s


class GuardTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.up = start(Fake)

    @classmethod
    def tearDownClass(cls):
        cls.up.shutdown()

    def guard(self, **env):
        # GUARD_HOST_ONLY=0: the fake upstream listens on loopback, not on host.docker.internal.
        base = {"GUARD_UPSTREAM": "http://127.0.0.1:%d" % self.up.server_address[1], "GUARD_LISTEN": "127.0.0.1:0",
                "GUARD_HOST_ONLY": "0"}
        base.update({k: str(v) for k, v in env.items()})
        cfg = og.Config(base)
        srv = ThreadingHTTPServer(("127.0.0.1", 0), og.make_handler(cfg))
        srv.daemon_threads = True
        threading.Thread(target=srv.serve_forever, daemon=True).start()
        self.addCleanup(srv.server_close)
        self.addCleanup(srv.shutdown)
        return srv.server_address[1]

    def call(self, port, method, path, body=None, headers=None, raw=None):
        c = http.client.HTTPConnection("127.0.0.1", port, timeout=10)
        data = raw if raw is not None else (json.dumps(body).encode() if body is not None else None)
        h = dict(headers or {})
        if data is not None:
            h.setdefault("Content-Type", "application/json")
        c.request(method, path, body=data, headers=h)
        r = c.getresponse()
        return r.status, r.read(), r

    def test_blocked_paths_never_reach_the_upstream(self):
        port = self.guard()
        SEEN.clear()
        for method, path in [("POST", "/api/pull"), ("POST", "/api/push"), ("POST", "/api/create"), ("DELETE", "/api/delete"),
                             ("POST", "/api/copy"), ("POST", "/api/blobs/sha256:" + "a" * 64), ("HEAD", "/api/blobs/x"),
                             ("POST", "/v1/chat/completions"), ("GET", "/"), ("GET", "/api/tags/../pull"), ("POST", "/api/chat/../pull"),
                             ("GET", "/api/pull"), ("PUT", "/api/chat"), ("GET", "/api/chat")]:
            status, _, _ = self.call(port, method, path, {"model": "m"} if method in ("POST", "PUT", "DELETE") else None)
            self.assertIn(status, (403, 405, 501), (method, path, status))
        self.assertEqual(SEEN, [])

    def test_allowed_calls_forward_with_minimal_headers(self):
        port = self.guard()
        SEEN.clear()
        status, body, r = self.call(port, "POST", "/api/chat", {"model": "llama3.2:1b", "messages": [{"role": "user", "content": "hi"}], "stream": True},
                                    headers={"Authorization": "Bearer secret", "Cookie": "a=b", "X-Forwarded-For": "1.2.3.4"})
        self.assertEqual(status, 200)
        self.assertIn(b"hi", body)
        self.assertIsNone(r.getheader("X-Secret-Host-Detail"))
        method, path, headers, sent = SEEN[0]
        self.assertEqual(path, "/api/chat")
        lower = {k.lower() for k in headers}
        self.assertFalse({"authorization", "cookie", "x-forwarded-for"} & lower)
        self.assertEqual(json.loads(sent)["options"]["num_predict"], 8192)
        self.assertEqual(self.call(port, "GET", "/api/tags")[0], 200)
        self.assertEqual(self.call(port, "GET", "/api/version?x=1")[0], 200)

    def test_body_rules(self):
        port = self.guard()
        SEEN.clear()
        msg = [{"role": "user", "content": "x"}]
        bad = [
            {"model": "m", "messages": msg, "template": "{{ .Prompt }}"},
            {"model": "m", "messages": msg, "raw": True},
            {"model": "../../etc/passwd", "messages": msg},
            {"model": "a b", "messages": msg},
            {"model": "m;rm", "messages": msg},
            {"model": "m", "messages": [{"role": "root", "content": "x"}]},
            {"model": "m", "messages": []},
            {"model": "m", "messages": msg, "stream": "yes"},
            {"model": "m", "messages": msg, "keep_alive": "forever"},
            {"model": "m", "messages": msg, "options": {"temperature": True}},
            {"model": "m", "messages": msg, "options": []},
            {"model": "x-cloud", "messages": msg},
        ]
        for b in bad:
            status, _, _ = self.call(port, "POST", "/api/chat", b)
            self.assertIn(status, (400, 403), b)
        for raw in (b"not json", b"[1]", b"{}"):
            self.assertEqual(self.call(port, "POST", "/api/chat", raw=raw)[0], 400)
        self.assertEqual(SEEN, [])

    def test_options_are_restricted(self):
        port = self.guard(GUARD_MAX_NUM_PREDICT=100)
        SEEN.clear()
        self.call(port, "POST", "/api/generate", {"model": "m", "prompt": "p", "options": {
            "num_predict": -1, "num_ctx": 10**9, "num_gpu": 99, "main_gpu": 1, "use_mmap": False, "num_thread": 64, "temperature": 0.2}})
        opts = json.loads(SEEN[0][3])["options"]
        self.assertEqual(opts, {"num_predict": 100, "num_ctx": 131072, "temperature": 0.2})

    def test_operator_placement_overrides_the_client(self):
        """GUARD_NUM_GPU / GUARD_NUM_THREAD (CPU eval rounds on the host Ollama) win over anything sent."""
        port = self.guard(GUARD_NUM_GPU=0, GUARD_NUM_THREAD=12)
        SEEN.clear()
        msg = [{"role": "user", "content": "x"}]
        # SECURITY: the client's own num_gpu/num_thread are dropped; the operator's values are written in.
        self.call(port, "POST", "/api/chat", {"model": "m", "messages": msg, "options": {"num_gpu": 99, "num_thread": 64, "temperature": 0}})
        self.call(port, "POST", "/api/generate", {"model": "m", "prompt": "", "keep_alive": -1})
        self.call(port, "POST", "/api/embed", {"model": "m", "input": "x"})
        self.call(port, "POST", "/api/show", {"model": "m"})
        opts = [json.loads(b[3]).get("options") for b in SEEN]
        self.assertEqual(opts[0], {"temperature": 0, "num_predict": 8192, "num_gpu": 0, "num_thread": 12})
        self.assertEqual(opts[1], {"num_predict": 8192, "num_gpu": 0, "num_thread": 12})
        self.assertEqual(opts[2], {"num_gpu": 0, "num_thread": 12})
        self.assertIsNone(opts[3])  # /api/show is not an inference call
        # Unset (the default): nothing is added, as before.
        port = self.guard()
        SEEN.clear()
        self.call(port, "POST", "/api/chat", {"model": "m", "messages": msg})
        self.assertEqual(json.loads(SEEN[0][3])["options"], {"num_predict": 8192})
        # Malformed values refuse start-up instead of being clamped.
        for env in ({"GUARD_NUM_GPU": "-1"}, {"GUARD_NUM_GPU": "1000"}, {"GUARD_NUM_THREAD": "0"},
                    {"GUARD_NUM_THREAD": "8.5"}, {"GUARD_NUM_GPU": "zero"}):
            with self.assertRaises(ValueError):
                og.Config(env)

    def test_profile_context_per_task(self):
        """GUARD_NUM_CTX (setup.sh --hardware) is written into chat and generate calls and caps num_ctx; embed keeps its own."""
        port = self.guard(GUARD_NUM_CTX=16384)
        SEEN.clear()
        msg = [{"role": "user", "content": "x"}]
        self.call(port, "POST", "/api/chat", {"model": "m", "messages": msg, "options": {"num_ctx": 131072, "temperature": 0}})
        self.call(port, "POST", "/api/generate", {"model": "m", "prompt": "p"})
        self.call(port, "POST", "/api/embed", {"model": "m", "input": "x", "options": {"num_ctx": 512}})
        opts = [json.loads(b[3]).get("options") for b in SEEN]
        self.assertEqual(opts[0], {"num_ctx": 16384, "temperature": 0, "num_predict": 8192})
        self.assertEqual(opts[1], {"num_predict": 8192, "num_ctx": 16384})
        self.assertEqual(opts[2], {"num_ctx": 512, "num_predict": 8192})  # embed keeps its own context
        # Out-of-range or malformed values refuse start-up (fail closed).
        for bad in ("2047", "262145", "16k", "-1"):
            with self.assertRaises(ValueError):
                og.Config({"GUARD_HOST_ONLY": "0", "GUARD_UPSTREAM": "http://127.0.0.1:1", "GUARD_NUM_CTX": bad})

    def test_size_and_rate_and_model_list(self):
        port = self.guard(GUARD_MAX_BODY=1024)
        self.assertEqual(self.call(port, "POST", "/api/chat", raw=b'{"model":"m","messages":[{"role":"user","content":"' + b"a" * 2000 + b'"}]}')[0], 413)
        port = self.guard(GUARD_RATE=1, GUARD_BURST=2)
        codes = [self.call(port, "GET", "/api/tags")[0] for _ in range(6)]
        self.assertIn(429, codes)
        port = self.guard(GUARD_MODELS="only:one")
        msg = [{"role": "user", "content": "x"}]
        self.assertEqual(self.call(port, "POST", "/api/chat", {"model": "other:1", "messages": msg})[0], 403)
        self.assertEqual(self.call(port, "POST", "/api/chat", {"model": "only:one", "messages": msg})[0], 200)
        port = self.guard(GUARD_ALLOW_CLOUD=1)
        self.assertEqual(self.call(port, "POST", "/api/chat", {"model": "gpt-oss:120b-cloud", "messages": msg})[0], 200)

    def test_status_reads_have_their_own_in_flight_pool(self):
        # PC run 2026-11-22: status reads and chats shared the in-flight limit, so each could starve the other. Status
        # GETs now have their own pool of the same size; chats are still limited to GUARD_MAX_CONCURRENT.
        slow = start(SlowChat)
        self.addCleanup(slow.shutdown)
        cfg = og.Config({"GUARD_UPSTREAM": "http://127.0.0.1:%d" % slow.server_address[1], "GUARD_LISTEN": "127.0.0.1:0",
                         "GUARD_HOST_ONLY": "0", "GUARD_MAX_CONCURRENT": "1"})
        srv = ThreadingHTTPServer(("127.0.0.1", 0), og.make_handler(cfg))
        srv.daemon_threads = True
        threading.Thread(target=srv.serve_forever, daemon=True).start()
        self.addCleanup(srv.server_close)
        self.addCleanup(srv.shutdown)
        port = srv.server_address[1]
        msg = [{"role": "user", "content": "x"}]
        first = []
        t = threading.Thread(target=lambda: first.append(self.call(port, "POST", "/api/chat", {"model": "m:1", "messages": msg})[0]))
        t.start()
        import time
        time.sleep(0.3)  # the first chat now holds the only chat slot
        self.assertEqual(self.call(port, "GET", "/api/ps")[0], 200, "a status read was refused while a chat ran")
        self.assertEqual(self.call(port, "POST", "/api/chat", {"model": "m:1", "messages": msg})[0], 429)
        t.join(5)
        self.assertEqual(first, [200])

    def test_config_is_validated(self):
        for env in ({"GUARD_UPSTREAM": "https://host:11434"}, {"GUARD_UPSTREAM": "http://host:11434/path"}, {"GUARD_UPSTREAM": "http://u:p@host:1"},
                    {"GUARD_UPSTREAM": "http://host:99999"}, {"GUARD_LISTEN": "localhost"}, {"GUARD_MODELS": "ok,bad name"}):
            with self.assertRaises(ValueError):
                og.Config(env)

    def test_host_only_is_the_default(self):
        """SECURITY: by default the guard refuses any upstream but the host, so it cannot reach the LAN."""
        for up in ("http://192.168.1.10:11434", "http://10.0.0.5:11434", "http://nas.lan:11434",
                   "http://127.0.0.1:11434", "http://example.org:11434", "http://host.docker.internal.evil.org:11434"):
            with self.assertRaises(ValueError):
                og.Config({"GUARD_UPSTREAM": up})
        self.assertTrue(og.Config({}).host_only)
        self.assertEqual(og.Config({"GUARD_UPSTREAM": "http://HOST.docker.internal:11500"}).up_port, 11500)
        # The volunteer may opt out on purpose; a value other than 0 or 1 is refused.
        self.assertFalse(og.Config({"GUARD_UPSTREAM": "http://192.168.1.10:11434", "GUARD_HOST_ONLY": "0"}).host_only)
        for bad in ("", "yes", "true", "2"):
            with self.assertRaises(ValueError):
                og.Config({"GUARD_HOST_ONLY": bad})

    def test_unreachable_upstream_is_a_fixed_502(self):
        port = self.guard(GUARD_UPSTREAM="http://127.0.0.1:1")
        status, body, _ = self.call(port, "GET", "/api/tags")
        self.assertEqual(status, 502)
        self.assertEqual(json.loads(body), {"error": "upstream unreachable"})


if __name__ == "__main__":
    unittest.main()
