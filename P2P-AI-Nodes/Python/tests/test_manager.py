"""Tests for the P2P-AI Node Manager (p2pmanager): loopback status client, redacted config view, dashboard server.

Security tests (malicious inputs): non-loopback addresses, redirects, oversized and hostile status bodies, DNS
rebinding Host headers, token reuse, path traversal, unsupported methods, key/token contents never exposed.
Everything runs on 127.0.0.1 with ephemeral ports; no network access is needed.
"""
import http.client
import http.server
import json
import pathlib
import sys
import threading

import pytest

sys.path.insert(0, str(pathlib.Path(__file__).parents[1]))
from p2pmanager import config_view, server, status_client  # noqa: E402

KEY_SECRET = "a" * 64
TOKEN_SECRET = "enroll-token-should-never-leak-1234"

STATUS = {"peer_id": "ab" * 20, "mode": "PUBLIC", "registered": True, "version": "0.1.0", "active_jobs": 1,
          "loaded": ["llama3.2:1b"], "counters": {"jobs_ok": 3},
          "hardware": {"cpu_cores": 8, "ram_gb": 15.5, "gpus": [{"vendor": "nvidia", "model": "RTX", "vram_gb": 8.0}]},
          "secret_seed": KEY_SECRET}


class FakeNode:
    """A loopback HTTP server standing in for a node's status server. ``routes`` maps path -> (code, body, headers)."""

    def __init__(self, routes):
        outer = self
        self.routes = routes

        class H(http.server.BaseHTTPRequestHandler):
            def do_GET(self):
                code, body, headers = outer.routes.get(self.path, (404, b"{}", {}))
                self.send_response(code)
                for k, v in headers.items():
                    self.send_header(k, v)
                self.send_header("Content-Length", str(len(body)))
                self.end_headers()
                self.wfile.write(body)

            def log_message(self, *a):
                pass

        self.httpd = http.server.ThreadingHTTPServer(("127.0.0.1", 0), H)
        self.addr = f"127.0.0.1:{self.httpd.server_address[1]}"
        threading.Thread(target=self.httpd.serve_forever, daemon=True).start()

    def close(self):
        self.httpd.shutdown()
        self.httpd.server_close()


def ok_routes(status=None):
    return {"/healthz": (200, b'{"ok":true}', {}), "/status": (200, json.dumps(status or STATUS).encode(), {})}


@pytest.fixture
def node():
    n = FakeNode(ok_routes())
    yield n
    n.close()


@pytest.fixture
def cfg_file(tmp_path, node):
    (tmp_path / "node.key").write_text(KEY_SECRET)
    (tmp_path / "enroll.token").write_text(TOKEN_SECRET)
    cfg = {"node_name": "n1", "gateway_url": "https://gw.example", "gateway_id": "gw-1",
           "gateway_public_key_hex": "0" * 64, "identity_key_file": "node.key", "enroll_token_file": "enroll.token",
           "status_listen": node.addr, "unknown_key": "dropped"}
    p = tmp_path / "node.json"
    p.write_text(json.dumps(cfg))
    return p


@pytest.fixture
def mgr(cfg_file):
    m = server.Manager(str(cfg_file), "127.0.0.1:0")
    m.start()
    yield m
    m.shutdown()


def request(mgr, method, path, headers=None, host=None):
    """Send one request to the manager and return (status, headers dict, body bytes)."""
    port = mgr.httpd.server_address[1]
    c = http.client.HTTPConnection("127.0.0.1", port, timeout=5)
    h = {"Host": host or f"127.0.0.1:{port}"}
    h.update(headers or {})
    c.request(method, path, headers=h)
    r = c.getresponse()
    body = r.read()
    c.close()
    return r.status, {k.lower(): v for k, v in r.getheaders()}, body


def login(mgr):
    """Sign in with a fresh one-time token and return the Cookie header value."""
    path = mgr.login_url()[len(mgr.origin):]
    code, h, _ = request(mgr, "GET", path)
    assert code == 303
    return h["set-cookie"].split(";")[0]


# ---- status client ----

@pytest.mark.parametrize("addr", ["127.0.0.1:8081", "localhost:1", "[::1]:8081", "127.5.5.5:65535"])
def test_parse_loopback_accepts(addr):
    status_client.parse_loopback(addr)


@pytest.mark.parametrize("addr", ["", "10.0.0.1:8081", "0.0.0.0:8081", "example.com:80", "127.0.0.1",
                                  "127.0.0.1:0", "127.0.0.1:70000", "[::]:80", "localhost.evil.com:80",
                                  "169.254.169.254:80", None, "1" * 100])
def test_parse_loopback_refuses(addr):
    with pytest.raises(ValueError):
        status_client.parse_loopback(addr)


def test_fetch_ok_and_sanitized(node):
    snap = status_client.fetch(node.addr)
    assert snap["reachable"] and snap["healthy"]
    s = snap["status"]
    assert s["peer_id"] == "ab" * 20 and s["loaded"] == ["llama3.2:1b"] and s["hardware"]["cpu_cores"] == 8
    assert "secret_seed" not in s and KEY_SECRET not in json.dumps(s)  # allow-list drops unknown fields


def test_sanitize_hostile_values():
    s = status_client.sanitize_status({"peer_id": "x\x1b[31m\ny" + "z" * 500, "registered": "yes",
                                       "loaded": [{"name": "m"}, 5, "n"] * 50, "counters": {"a": True, "b": 2},
                                       "active_jobs": float("nan"), "hardware": "bad"})
    assert "\x1b" not in s["peer_id"] and "\n" not in s["peer_id"] and len(s["peer_id"]) == 200
    assert s["registered"] is None and s["active_jobs"] is None
    assert len(s["loaded"]) <= status_client.MAX_LIST and s["counters"] == {"b": 2}
    with pytest.raises(status_client.StatusError):
        status_client.sanitize_status([1, 2])


@pytest.mark.parametrize("gpus,count,listed", [(2, 2, 0), ([{"vendor": "amd", "model": "x", "vram_gb": 16}], 1, 1),
                                               (-1, None, 0), ("many", None, 0), (True, None, 0)])
def test_sanitize_gpu_shapes(gpus, count, listed):
    """Rust and C++ nodes report a GPU count; the others report a list."""
    hw = status_client.sanitize_status({"hardware": {"gpus": gpus}})["hardware"]
    assert hw["gpu_count"] == count and len(hw["gpus"]) == listed


@pytest.mark.parametrize("routes,needle", [
    ({"/healthz": (302, b"", {"Location": "http://10.0.0.1/"})}, "HTTP 302"),  # redirect is not followed
    ({"/healthz": (200, b'{"ok":true}', {}), "/status": (200, b"x" * (status_client.MAX_BODY + 10), {})}, "too large"),
    ({"/healthz": (200, b'{"ok":true}', {}), "/status": (200, b"not json", {})}, "not JSON"),
    ({"/healthz": (500, b"", {})}, "HTTP 500"),
])
def test_fetch_failures(routes, needle):
    n = FakeNode(routes)
    try:
        snap = status_client.fetch(n.addr)
    finally:
        n.close()
    assert not snap["reachable"] and needle in snap["error"]


def test_fetch_unreachable():
    n = FakeNode({})
    addr = n.addr
    n.close()
    snap = status_client.fetch(addr)
    assert not snap["reachable"] and snap["error"] == "node status server is not reachable"


# ---- config view ----

def test_config_view_redacts(cfg_file):
    v = config_view.read(str(cfg_file))
    assert v["valid"] and v["settings"]["node_name"] == "n1"
    dumped = json.dumps(v)
    assert KEY_SECRET not in dumped and TOKEN_SECRET not in dumped and "unknown_key" not in dumped


def test_config_view_invalid_and_missing(tmp_path):
    p = tmp_path / "bad.json"
    p.write_text('{"node_name": "x", "gateway_url": "ftp://x", "gateway_id": "g", "gateway_public_key_hex": "0"}')
    v = config_view.read(str(p))
    assert not v["valid"] and "gateway_url" in v["error"] and v["settings"]["node_name"] == "x"
    v = config_view.read(str(tmp_path / "missing.json"))
    assert not v["valid"] and v["error"] == "cannot read config file"


# ---- server ----

def test_refuses_non_loopback_bind(cfg_file):
    for listen in ("0.0.0.0:0", "192.168.1.5:0", "example.com:0"):
        with pytest.raises(ValueError):
            server.Manager(str(cfg_file), listen)


def test_requires_session(mgr):
    assert request(mgr, "GET", "/")[0] == 401
    code, _, body = request(mgr, "GET", "/api/status")
    assert code == 401 and b"not signed in" in body
    assert request(mgr, "GET", "/api/status", {"Cookie": "p2pm_session=guess"})[0] == 401


def test_login_once_and_dashboard(mgr):
    url = mgr.login_url()[len(mgr.origin):]
    code, h, _ = request(mgr, "GET", url)
    assert code == 303 and h["location"] == "/"
    cookie = h["set-cookie"]
    assert "HttpOnly" in cookie and "SameSite=Strict" in cookie
    assert request(mgr, "GET", url)[0] == 403  # single use
    assert request(mgr, "GET", "/login?token=" + "x" * 43)[0] == 403
    c = cookie.split(";")[0]
    code, h, body = request(mgr, "GET", "/", {"Cookie": c})
    assert code == 200 and b"P2P-AI Node" in body
    assert "script-src 'self'" in h["content-security-policy"] and h["x-frame-options"] == "DENY"
    assert h["x-content-type-options"] == "nosniff" and h["cache-control"] == "no-store"
    code, _, body = request(mgr, "GET", "/api/status", {"Cookie": c})
    snap = json.loads(body)
    assert code == 200 and snap["reachable"] and snap["status"]["registered"] is True
    code, _, body = request(mgr, "GET", "/api/config", {"Cookie": c})
    assert code == 200 and TOKEN_SECRET.encode() not in body and KEY_SECRET.encode() not in body


def test_expired_token(mgr, monkeypatch):
    url = mgr.login_url()[len(mgr.origin):]
    real = server.time.monotonic
    monkeypatch.setattr(server.time, "monotonic", lambda: real() + server.LOGIN_TOKEN_TTL_S + 1)
    assert request(mgr, "GET", url)[0] == 403


def test_dns_rebinding_host_refused(mgr):
    c = login(mgr)
    port = mgr.httpd.server_address[1]
    for host in (f"evil.example:{port}", "127.0.0.1:1", "", f"127.0.0.1:{port}.evil"):
        assert request(mgr, "GET", "/api/status", {"Cookie": c}, host=host or " ")[0] == 421
    assert request(mgr, "GET", "/api/status", {"Cookie": c}, host=f"localhost:{port}")[0] == 200


def test_static_allow_list_and_methods(mgr):
    c = login(mgr)
    assert request(mgr, "GET", "/static/app.js", {"Cookie": c})[0] == 200
    # The logo is served as a PNG; the tray-only logo is not on the allow-list.
    st, hdrs, body = request(mgr, "GET", "/static/logo-node.png", {"Cookie": c})
    assert st == 200 and hdrs["content-type"] == "image/png" and body[:8] == b"\x89PNG\r\n\x1a\n"
    assert request(mgr, "GET", "/static/logo-node.png")[0] == 401  # still needs a session
    for path in ("/static/../server.py", "/static/index.html", "/static/logo-tray.png", "/static/%2e%2e/server.py", "/static/"):
        assert request(mgr, "GET", path, {"Cookie": c})[0] == 404
    for method in ("PUT", "DELETE", "PATCH", "OPTIONS"):
        assert request(mgr, method, "/api/status", {"Cookie": c})[0] == 405
    assert request(mgr, "POST", "/api/status", {"Cookie": c})[0] == 403  # POST without Origin/CSRF
    url = mgr.login_url()[len(mgr.origin):]
    assert request(mgr, "HEAD", url)[0] == 405  # a HEAD prefetch does not consume the token
    assert request(mgr, "GET", url)[0] == 303


def test_session_table_bounded(mgr):
    cookies = [login(mgr) for _ in range(server.MAX_SESSIONS + 3)]
    assert len(mgr.auth._sessions) == server.MAX_SESSIONS
    assert request(mgr, "GET", "/api/about", {"Cookie": cookies[-1]})[0] == 200
    assert request(mgr, "GET", "/api/about", {"Cookie": cookies[0]})[0] == 401  # oldest evicted


def test_node_down_reported(cfg_file, tmp_path):
    m = server.Manager(str(cfg_file), "127.0.0.1:0", status_addr="127.0.0.1:1")
    m.start()
    try:
        snap = m.snapshot()
    finally:
        m.shutdown()
    assert not snap["reachable"] and snap["address"] == "127.0.0.1:1"


def test_cli_usage_errors(cfg_file):
    from p2pmanager.__main__ import main
    assert main(["--version"]) == 0
    assert main([]) == 2
    assert main(["--config", str(cfg_file), "--listen", "0.0.0.0:0", "--no-browser"]) == 2
