"""Tests of the Python client against loopback test gateways (http.server in a thread; TLS ones with openssl).

What it checks: the constructor's URL, key and option checks; the headers sent and the base path; the error format and
that no error or repr holds the key; redirects are not followed; the response, SSE line and download caps; streamed
chat (comments, chunks, [DONE], error events, a cut stream, early exit); id allow-lists (nothing is sent for a bad id);
multipart upload (bytes and a file object); download digest checks; TLS with a private CA, without it, and a server
limited to TLS 1.1.
SECURITY: CWE-319, CWE-295, CWE-601, CWE-113, CWE-22, CWE-400, CWE-345, CWE-532, CWE-117.
Run: python3 -m unittest discover -s tests (from P2P-AI-Clients/Python), or python3 -m pytest -q.
"""
from __future__ import annotations

import hashlib
import io
import json
import os
import shutil
import ssl
import subprocess
import sys
import tempfile
import threading
import unittest
import warnings
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
from p2pai import MAX_SSE_LINE, APIError, Client, InvalidIdError  # noqa: E402

KEY = "p2p-test-0123456789abcdef0123456789abcdef"


class Gateway:
    """A loopback test gateway: handler(h, body) answers each request; hits counts them."""

    def __init__(self, handler, tls_ctx: ssl.SSLContext | None = None) -> None:
        outer = self
        self.hits = 0
        self.seen: dict = {}

        class H(BaseHTTPRequestHandler):
            protocol_version = "HTTP/1.1"

            def log_message(self, *a):  # quiet
                pass

            def _any(self):
                outer.hits += 1
                outer.seen = {"path": self.path, "headers": dict(self.headers), "method": self.command}
                body = b""
                if self.headers.get("Transfer-Encoding", "").lower() == "chunked":
                    while True:
                        size = int(self.rfile.readline().strip(), 16)
                        if size == 0:
                            self.rfile.readline()
                            break
                        body += self.rfile.read(size)
                        self.rfile.readline()
                elif self.headers.get("Content-Length"):
                    body = self.rfile.read(int(self.headers["Content-Length"]))
                handler(self, body)

            do_GET = do_POST = do_DELETE = do_PUT = do_PATCH = _any

        self.srv = ThreadingHTTPServer(("127.0.0.1", 0), H)
        if tls_ctx:
            self.srv.socket = tls_ctx.wrap_socket(self.srv.socket, server_side=True)
        self.url = f"{'https' if tls_ctx else 'http'}://127.0.0.1:{self.srv.server_address[1]}"
        threading.Thread(target=self.srv.serve_forever, daemon=True).start()

    def close(self):
        self.srv.shutdown()
        self.srv.server_close()


def send(h, status, body, headers=None, ctype="application/json"):
    raw = body if isinstance(body, bytes) else (body if isinstance(body, str) else json.dumps(body)).encode()
    h.send_response(status)
    h.send_header("Content-Type", ctype)
    h.send_header("Content-Length", str(len(raw)))
    for k, v in (headers or {}).items():
        h.send_header(k, v)
    h.end_headers()
    h.wfile.write(raw)


class GatewayCase(unittest.TestCase):
    def gw(self, handler, tls=None) -> Gateway:
        g = Gateway(handler, tls)
        self.addCleanup(g.close)
        return g


class ConstructorTest(unittest.TestCase):
    def test_checks(self):
        for u in ("https://gw.example:8080", "http://127.0.0.1:8080", "http://[::1]:1/", "http://localhost:9/base/"):
            Client(u, KEY)
        for u in ("", "gw.example", "ftp://gw.example", "http://gw.example", "http://10.0.0.1:8080",
                  "https://user:pw@gw.example", "https://gw.example/?a=1", "https://gw.example/#x",
                  "http://127.0.0.2.example", "https://gw.example:99999"):
            with self.assertRaises(ValueError, msg=u):
                Client(u, KEY)
        Client("http://gw.example", KEY, allow_insecure_http=True)
        for k in ("", "a\r\nX-Evil: 1", "a b", "k" * 513, "kéy"):
            with self.assertRaises(ValueError) as cm:
                Client("https://gw.example", k)
            if k:
                self.assertNotIn(k, str(cm.exception))
        with self.assertRaises(ValueError):
            Client("https://gw.example", KEY, trust="root")
        with tempfile.TemporaryDirectory() as d:
            with self.assertRaises(ValueError):
                Client("https://gw.example", KEY, ca_file=os.path.join(d, "none.pem"))
            Path(d, "bad.pem").write_text("not a cert")
            with self.assertRaises(ValueError):
                Client("https://gw.example", KEY, ca_file=os.path.join(d, "bad.pem"))
        with self.assertRaises(ValueError):
            Client("https://gw.example", KEY, user_agent="a\nb")
        c = Client("https://gw.example/x/", KEY)
        self.assertEqual(c.base_url, "https://gw.example/x")
        # SECURITY: neither repr nor str nor vars shows the key in a printable attribute name (CWE-532).
        self.assertNotIn(KEY, repr(c) + str(c))


class TransportTest(GatewayCase):
    def test_headers_and_base_path(self):
        g = self.gw(lambda h, b: send(h, 200, {"status": "ok", "nodes_online": 3}))
        c = Client(g.url, KEY)
        self.assertEqual(c.health(), {"status": "ok", "nodes_online": 3})
        hd = g.seen["headers"]
        self.assertEqual(hd["Authorization"], "Bearer " + KEY)
        self.assertTrue(hd["User-Agent"].startswith("p2pai-py/"))
        self.assertNotIn("X-P2P-Trust", hd)
        self.assertEqual(g.seen["path"], "/health")
        c2 = Client(g.url + "/prefix/", KEY, trust="private", user_agent="app/1")
        c2.health()
        self.assertEqual(g.seen["path"], "/prefix/health")
        self.assertEqual(g.seen["headers"]["X-P2P-Trust"], "private")
        self.assertTrue(g.seen["headers"]["User-Agent"].startswith("app/1 p2pai-py/"))

    def test_api_errors(self):
        def h(hh, b):
            if hh.path == "/v1/usage":
                send(hh, 429, '{"error":{"message":"quota\\u001b[31m exceeded\\nforged","type":"rate_limit","code":"quota_exceeded"}}',
                     {"X-Request-Id": "req-0123456789abcdef", "Retry-After": "30"})
            elif hh.path == "/v1/files":
                send(hh, 401, {"error": "invalid key"})
            else:
                send(hh, 502, b"<html>bad gateway</html>", ctype="text/html")
        c = Client(self.gw(h).url, KEY)
        with self.assertRaises(APIError) as cm:
            c.usage()
        e = cm.exception
        self.assertEqual((e.status, e.code, e.retry_after, e.request_id), (429, "quota_exceeded", 30, "req-0123456789abcdef"))
        # SECURITY: control characters removed, and no key in the error (CWE-117, CWE-532).
        self.assertNotRegex(str(e), "[\x1b\n]")
        self.assertNotIn(KEY, str(e))
        with self.assertRaises(APIError) as cm:
            c.files()
        self.assertEqual((cm.exception.status, cm.exception.detail), (401, "invalid key"))
        with self.assertRaises(APIError) as cm:
            c.models()
        self.assertEqual((cm.exception.status, cm.exception.detail), (502, ""))

    def test_redirect_not_followed(self):
        other = self.gw(lambda h, b: send(h, 200, {}))
        g = self.gw(lambda h, b: send(h, 302, b"", {"Location": other.url + "/steal"}))
        with self.assertRaises(APIError) as cm:
            Client(g.url, KEY).models()
        self.assertEqual(cm.exception.status, 302)
        self.assertEqual(other.hits, 0, "the redirect was followed")

    def test_response_cap_and_bad_json(self):
        g = self.gw(lambda h, b: send(h, 200, {"data": [{"id": "m" * 2000}]} if h.path == "/v1/models" else '{"data":'))
        c = Client(g.url, KEY, max_response_bytes=1024)
        with self.assertRaisesRegex(ValueError, "max_response_bytes"):
            c.models()
        with self.assertRaisesRegex(ValueError, "not valid JSON"):
            c.usage()


class ChatTest(GatewayCase):
    def test_chat_typed_fields_win(self):
        got = {}

        def h(hh, b):
            got.update(json.loads(b))
            send(hh, 200, {"id": "c1", "choices": [{"index": 0, "message": {"role": "assistant", "content": "pong"}}],
                           "usage": {"total_tokens": 4}})
        c = Client(self.gw(h).url, KEY)
        r = c.chat("m:1b", [{"role": "user", "content": "ping"}], temperature=0.2,
                   extra={"model": "evil", "stream": True, "messages": [], "p2p": {"tools": "inline"}})
        self.assertEqual(r["choices"][0]["message"]["content"], "pong")
        self.assertEqual((got["model"], got["stream"], got["temperature"], got["p2p"]), ("m:1b", False, 0.2, {"tools": "inline"}))
        self.assertEqual(len(got["messages"]), 1)

    def sse(self, lines):
        def h(hh, b):
            body = json.loads(b or b"{}")
            if body.get("stream") is not True or hh.headers.get("Accept") != "text/event-stream":
                send(hh, 400, {})
                return
            send(hh, 200, "".join(x + "\n" for x in lines).encode(), {"X-Request-Id": "req-s"}, ctype="text/event-stream")
        return Client(self.gw(h).url, KEY)

    @staticmethod
    def chunk(s):
        return "data: " + json.dumps({"choices": [{"index": 0, "delta": {"content": s}}]})

    def read(self, c):
        return "".join((ch["choices"][0]["delta"].get("content") or "") for ch in c.chat_stream("m", [{"role": "user", "content": "x"}]))

    def test_stream(self):
        c = self.sse([': p2p {"stage":"queued"}', "", self.chunk("hel"), "", "event: x", "id: 4", self.chunk("lo"), "",
                      "data: [DONE]", "", self.chunk("after")])
        self.assertEqual(self.read(c), "hello")
        c = self.sse([self.chunk("a"), 'data: {"error":{"message":"node lost","code":"upstream_error"}}', self.chunk("b")])
        with self.assertRaises(APIError) as cm:
            self.read(c)
        self.assertEqual((cm.exception.code, cm.exception.request_id), ("upstream_error", "req-s"))
        with self.assertRaisesRegex(ConnectionError, "before \\[DONE\\]"):
            self.read(self.sse([self.chunk("a")]))
        # SECURITY: a line over 1 MiB ends the stream (CWE-400).
        with self.assertRaisesRegex(ValueError, "1 MiB"):
            self.read(self.sse(["data: " + "x" * (MAX_SSE_LINE + 10)]))
        with self.assertRaisesRegex(ValueError, "not valid JSON"):
            self.read(self.sse(["data: {not json"]))
        g = self.gw(lambda h, b: send(h, 200, {}))
        with self.assertRaisesRegex(ValueError, "event stream"):
            self.read(Client(g.url, KEY))
        # Leaving early closes the stream without an error.
        it = self.sse([self.chunk("a"), self.chunk("b"), "data: [DONE]"]).chat_stream("m", [])
        self.assertEqual(next(it)["choices"][0]["delta"]["content"], "a")
        it.close()


class IdsTest(GatewayCase):
    def test_ids_checked_before_sending(self):
        g = self.gw(lambda h, b: send(h, 200, {}))
        c = Client(g.url, KEY)
        for i in ("", "../admin", "a/b", "a?b", "a%2fb", "a" * 129, "a b"):
            for fn in (c.file, c.project, c.job, c.delete_file, c.delete_project):
                with self.assertRaises(InvalidIdError, msg=f"{fn.__name__}({i!r})"):
                    fn(i)
            with self.assertRaises(InvalidIdError):
                c.download_file(i, io.BytesIO())
        for m in ("", "../x", "a/../b", "m?x", "-m"):
            with self.assertRaises(InvalidIdError):
                c.model(m)
        for p in ("/admin", "/v1/../admin", "/v1/x?y=1", "/v1/a%2f", "/v1//x", "v1/x", "/v1/x/"):
            with self.assertRaises(ValueError, msg=p):
                c.raw("GET", p)
        with self.assertRaises(ValueError):
            c.raw("TRACE", "/v1/x")
        self.assertEqual(g.hits, 0, "requests were sent for bad ids")
        c.model("library/qwen2.5:7b")
        self.assertEqual(g.seen["path"], "/v1/models/library/qwen2.5:7b")
        c.raw("GET", "/v1/toolkits")
        self.assertEqual(g.hits, 2)


class FilesTest(GatewayCase):
    def test_upload(self):
        def h(hh, b):
            boundary = hh.headers["Content-Type"].split("boundary=")[1]
            text = b.decode("latin1")
            name = text.split('filename="')[1].split('"')[0]
            purpose = text.split('name="purpose"\r\n\r\n')[1].split("\r\n")[0] if 'name="purpose"' in text else ""
            content = text.split("\r\n\r\n")[-1].replace(f"\r\n--{boundary}--\r\n", "")
            send(hh, 201, {"id": "a" * 32, "bytes": len(content), "filename": name, "purpose": purpose})
        c = Client(self.gw(h).url, KEY)
        f = c.upload_file("..\\dir/../notes.txt", b"hello", "assistants")
        self.assertEqual((f["filename"], f["bytes"], f["purpose"]), ("notes.txt", 5, "assistants"))
        f = c.upload_file("s.txt", io.BytesIO(b"abcde" * 30000))
        self.assertEqual((f["filename"], f["bytes"]), ("s.txt", 150000))
        for n in ("", "/", "a\nb", 'a"b'):
            with self.assertRaisesRegex(ValueError, "invalid file name"):
                c.upload_file(n, b"x")

    def test_download(self):
        content = b"file content"
        etag = '"' + hashlib.sha256(content).hexdigest() + '"'

        def h(hh, b):
            if hh.path == f"/v1/files/{'a' * 32}/content":
                send(hh, 200, content, {"ETag": etag}, ctype="application/octet-stream")
            elif hh.path == f"/v1/files/{'b' * 32}/content":
                send(hh, 200, b"tampered", {"ETag": etag}, ctype="application/octet-stream")
            else:
                send(hh, 200, b"z" * 100, ctype="application/octet-stream")
        c = Client(self.gw(h).url, KEY, max_download_bytes=50)
        out = io.BytesIO()
        self.assertEqual(c.download_file("a" * 32, out), len(content))
        self.assertEqual(out.getvalue(), content)
        with self.assertRaisesRegex(ValueError, "SHA-256"):
            c.download_file("b" * 32, io.BytesIO())
        with self.assertRaisesRegex(ValueError, "max_download_bytes"):
            c.download_file("c" * 32, io.BytesIO())

    def test_projects_runs_and_more(self):
        run_body = {}

        def h(hh, b):
            if hh.command == "POST" and hh.path == "/v1/projects":
                send(hh, 201, {"id": "1" * 32, "name": json.loads(b)["name"], "role": "owner"})
            elif hh.path == "/v1/projects":
                send(hh, 200, {"object": "list", "data": [{"id": "p1", "name": "a", "role": "viewer"}]})
            elif hh.command == "DELETE":
                send(hh, 200, {"deleted": True})
            elif hh.path == "/v1/runs":
                run_body.update(json.loads(b))
                send(hh, 200, {"job_id": "run-1", "status": "succeeded"})
            elif hh.path == "/v1/embeddings":
                send(hh, 200, {"model": "e", "data": [{"index": 0, "embedding": [1, 0.5]}]})
            elif hh.path == "/v1/usage":
                send(hh, 200, {"key_id": "k1", "remaining": 93})
            elif hh.path == "/v1/jobs/job-1":
                send(hh, 200, {"state": "running"})
            else:
                send(hh, 404, {"error": {"message": "not found", "code": "not_found"}})
        c = Client(self.gw(h).url, KEY)
        p = c.create_project("demo")
        self.assertEqual((p["name"], p["role"]), ("demo", "owner"))
        with self.assertRaises(ValueError):
            c.create_project(" ")
        self.assertEqual(c.projects()[0]["role"], "viewer")
        c.delete_project(p["id"])
        with self.assertRaises(ValueError):
            c.run([])
        self.assertEqual(c.run([{"argv": ["echo", "hi"]}], wall_s=30)["status"], "succeeded")
        self.assertEqual(run_body["wall_s"], 30)
        self.assertEqual(c.embeddings("e", "x")["data"][0]["embedding"][1], 0.5)
        self.assertEqual(c.usage()["remaining"], 93)
        self.assertEqual(c.job("job-1")["state"], "running")


@unittest.skipUnless(shutil.which("openssl"), "openssl is not installed")
class TLSTest(GatewayCase):
    def test_tls(self):
        with tempfile.TemporaryDirectory() as d:
            key, cert = os.path.join(d, "key.pem"), os.path.join(d, "cert.pem")
            # A self-signed P-256 certificate for 127.0.0.1; it is its own CA (test only).
            subprocess.run(["openssl", "req", "-x509", "-newkey", "ec", "-pkeyopt", "ec_paramgen_curve:prime256v1", "-nodes",
                            "-keyout", key, "-out", cert, "-days", "1", "-subj", "/CN=127.0.0.1",
                            "-addext", "subjectAltName=IP:127.0.0.1"], check=True, capture_output=True)

            def ctx(maxv=None):
                s = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
                s.load_cert_chain(cert, key)
                if maxv:
                    with warnings.catch_warnings():  # the old versions are deprecated: that is the point of the test
                        warnings.simplefilter("ignore", DeprecationWarning)
                        s.minimum_version = ssl.TLSVersion.TLSv1
                        s.maximum_version = maxv
                    s.set_ciphers("DEFAULT:@SECLEVEL=0")
                return s
            g = self.gw(lambda h, b: send(h, 200, {"data": [{"id": "m:1b"}]}), ctx())
            self.assertEqual(Client(g.url, KEY, ca_file=cert).models()[0]["id"], "m:1b")
            # SECURITY: without the CA the certificate is refused (CWE-295).
            with self.assertRaisesRegex(ConnectionError, "CERTIFICATE_VERIFY_FAILED|certificate"):
                Client(g.url, KEY).models()
            # SECURITY: a server limited to TLS 1.1 is refused (NIST SP 800-52r2).
            try:
                old = self.gw(lambda h, b: send(h, 200, {}), ctx(ssl.TLSVersion.TLSv1_1))
            except (ssl.SSLError, ValueError):
                self.skipTest("this OpenSSL cannot serve TLS 1.1 at all")
            with self.assertRaises(ConnectionError):
                Client(old.url, KEY, ca_file=cert).models()


if __name__ == "__main__":
    unittest.main()
