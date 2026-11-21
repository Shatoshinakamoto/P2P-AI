"""Bounded Ollama status reads (p2pnode/ollama.py ``_status_read``): /api/tags and /api/ps run on the heartbeat loop and
before a job is acknowledged, so a slow backend may hold them up for at most STATUS_TIMEOUT_S, after which the last
good answer (at most STATUS_STALE_S old) is used. Found by the first real-model load runs of 2026-11-17, where a busy
node's heartbeats came about 20 s late and the gateway failed its jobs (busy keep-alive).

Security: bounded waits (CWE-400); a stale answer is only the node's own earlier reading and expires; a dead backend
still fails fast (the breaker is not involved in a read timeout).
"""
import json
import pathlib
import sys
import threading
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

import pytest

sys.path.insert(0, str(pathlib.Path(__file__).parents[1]))
from p2pnode import ollama  # noqa: E402

MODEL = {"name": "m:1b", "model": "m:1b", "digest": "A" * 64, "size": 10, "size_vram": 5}


class _Slow(BaseHTTPRequestHandler):
    delay = [0.0]  # seconds every answer waits; shared with the test

    def log_message(self, *a):
        pass

    def do_GET(self):
        time.sleep(self.delay[0])
        body = json.dumps({"models": [MODEL], "version": "x"}).encode()
        try:
            self.send_response(200)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)
        except OSError:
            pass  # the client gave up (the timeout under test)


@pytest.fixture()
def slow_backend(monkeypatch):
    monkeypatch.setattr(ollama, "STATUS_TIMEOUT_S", 0.3)
    monkeypatch.setattr(ollama, "STATUS_STALE_S", 1.5)
    monkeypatch.setattr(ollama, "STATUS_COLD_TIMEOUT_S", 1.0)
    delay = [0.0]
    h = type("H", (_Slow,), {"delay": delay})
    srv = ThreadingHTTPServer(("127.0.0.1", 0), h)
    threading.Thread(target=srv.serve_forever, daemon=True).start()
    try:
        yield ollama.OllamaClient("http://127.0.0.1:%d" % srv.server_address[1]), delay
    finally:
        srv.shutdown()
        srv.server_close()


def test_slow_status_read_returns_the_last_good_answer_fast(slow_backend):
    o, delay = slow_backend
    assert [t["name"] for t in o.tags()] == ["m:1b"]
    assert [m["digest"] for m in o.ps()] == ["a" * 64]
    delay[0] = 2.0  # the backend is busy now: every status read would take 2 s
    t0 = time.monotonic()
    assert [t["name"] for t in o.tags()] == ["m:1b"]
    assert [m["name"] for m in o.ps()] == ["m:1b"]
    took = time.monotonic() - t0
    assert took < 1.5, "a slow backend held the status reads up for %.1f s" % took
    assert not o.down(), "a read timeout opened the breaker"


def test_stale_answer_expires(slow_backend):
    o, delay = slow_backend
    o.ps()
    delay[0] = 2.0
    time.sleep(1.6)  # past STATUS_STALE_S
    with pytest.raises(TimeoutError):
        o.ps()


def test_first_read_slower_than_the_status_timeout_still_succeeds(slow_backend):
    """PC re-run 2026-11-21: /api/tags took about 2.3 s (54 models) against a 2 s limit, so no read ever finished and
    the node never advertised a model. With nothing cached the read gets STATUS_COLD_TIMEOUT_S."""
    o, delay = slow_backend
    delay[0] = 0.6  # slower than STATUS_TIMEOUT_S (0.3), faster than STATUS_COLD_TIMEOUT_S (1.0)
    assert [t["name"] for t in o.tags()] == ["m:1b"]
    assert [m["name"] for m in o.ps()] == ["m:1b"]
    t0 = time.monotonic()
    assert [t["name"] for t in o.tags()] == ["m:1b"]  # now cached: bounded by STATUS_TIMEOUT_S again
    assert time.monotonic() - t0 < 0.55


def test_no_cached_answer_means_the_timeout_is_raised(slow_backend):
    o, delay = slow_backend
    delay[0] = 2.0
    t0 = time.monotonic()
    with pytest.raises(TimeoutError):
        o.tags()
    assert time.monotonic() - t0 < 1.5


def test_after_a_timeout_the_cached_answer_is_used_without_waiting_again(slow_backend):
    o, delay = slow_backend
    o.tags()
    delay[0] = 2.0
    o.tags()  # times out once (0.3 s) and answers from the cache
    t0 = time.monotonic()
    assert [t["name"] for t in o.tags()] == ["m:1b"]
    assert time.monotonic() - t0 < 0.1, "a read right after a timeout waited for the slow backend again"


def test_a_connect_timeout_is_an_outage_not_a_slow_read(slow_backend, monkeypatch):
    """A connect that times out (what a stopped backend looks like on Windows, which retries a refused loopback
    connect for about 2 s) trips the breaker and is raised; the cached answer must not hide it (fail closed)."""
    o, _ = slow_backend
    o.tags()  # a good answer is cached

    def no_answer(*a, **k):
        raise TimeoutError("connect timed out")

    monkeypatch.setattr(ollama.netpolicy, "connect_checked", no_answer)
    with pytest.raises(OSError):
        o.tags()
    assert o.down(), "a connect timeout did not open the breaker"
    with pytest.raises(OSError):  # and the retry window does not serve the cache either
        o.tags()
