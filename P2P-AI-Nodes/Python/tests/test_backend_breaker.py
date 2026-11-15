"""The backend circuit breaker (p2pnode/breaker.py): after a failed connect every backend call fails at once until a
probe reaches the backend again. Security: bounded waits on a dead backend (NIST SC-5, CWE-400)."""
import json
import pathlib
import socket
import sys
import threading
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

import pytest

sys.path.insert(0, str(pathlib.Path(__file__).parents[1]))
from p2pnode import breaker  # noqa: E402
from p2pnode.ollama import OllamaClient  # noqa: E402


class _H(BaseHTTPRequestHandler):
    status = 200

    def log_message(self, *a):
        pass

    def do_GET(self):
        body = json.dumps({"models": [], "version": "x"}).encode()
        self.send_response(self.status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)


def _serve(port=0, status=200):
    h = type("H", (_H,), {"status": status})
    srv = ThreadingHTTPServer(("127.0.0.1", port), h)
    threading.Thread(target=srv.serve_forever, daemon=True).start()
    return srv


@pytest.fixture(autouse=True)
def fast_probe(monkeypatch):
    monkeypatch.setattr(breaker, "PROBE_EVERY_S", 0.05)


def test_fails_fast_while_down_and_recovers():
    srv = _serve()
    port = srv.server_address[1]
    o = OllamaClient("http://127.0.0.1:%d" % port)
    assert o.tags() == [] and not o.down()
    srv.shutdown()
    srv.server_close()  # the backend is gone
    with pytest.raises(OSError):
        o.tags()
    assert o.down()
    t0 = time.monotonic()
    with pytest.raises(breaker.BackendDown):
        o.ps()
    assert time.monotonic() - t0 < 0.05, "an open breaker still waited"
    try:
        back = _serve(port)  # the backend comes back on the same port
    except OSError:
        pytest.skip("cannot bind the same port again on this host")
    try:
        end = time.monotonic() + 5
        while o.down():
            assert time.monotonic() < end, "the breaker did not close after the backend came back"
            time.sleep(0.02)
        assert o.tags() == []
    finally:
        back.shutdown()
        back.server_close()


def test_http_errors_do_not_open_it():
    srv = _serve(status=500)
    try:
        o = OllamaClient("http://127.0.0.1:%d" % srv.server_address[1])
        with pytest.raises(Exception):
            o.tags()
        assert not o.down(), "an HTTP 500 opened the breaker"
    finally:
        srv.shutdown()
        srv.server_close()


def test_a_free_port_never_seen_up_opens_it():
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        port = s.getsockname()[1]
    o = OllamaClient("http://127.0.0.1:%d" % port)
    with pytest.raises(OSError):
        o.tags()
    assert o.down()
