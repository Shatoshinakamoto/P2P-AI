"""Loopback HTTP server that serves the node dashboard to the local browser.

Routes:
- ``GET /login?token=<one-time token>``: exchanges a one-time launch token for a session cookie, then redirects to /.
- ``GET /``, ``GET /static/<file>``: the dashboard page and its script/stylesheet (session required).
- ``GET /api/status``: sanitized node health + status snapshot (session required).
- ``GET /api/config``: redacted node.json view (session required).
There are no mutation routes in this version; every other method or path is refused.

Trust boundaries and threats (STRIDE):
- Other local users / processes can connect to 127.0.0.1 (Spoofing, Information disclosure): every route except
  /login requires a session cookie that only the person who launched the manager can obtain, because the launch
  token is printed to their own console (or handed to their browser by the tray app) and is single-use with a
  2-minute lifetime (NIST IA-2, AC-3; CWE-306).
- Web pages in the same browser (CSRF, DNS rebinding): the ``Host`` header must be exactly the bound loopback
  address, which defeats DNS rebinding (CWE-350); the cookie is ``SameSite=Strict`` and ``HttpOnly``; the API is
  GET-only and returns JSON with ``X-Content-Type-Options: nosniff`` and ``Cross-Origin-Resource-Policy:
  same-origin`` so another origin cannot read it (CWE-352, ASVS V3.4, V13.2).
- XSS (Tampering): strict Content-Security-Policy with no inline script, and the page renders data with
  ``textContent`` only (CWE-79, ASVS V14.4).
- Network exposure: the server refuses to bind anything but a loopback address (CWE-668, GUI-PLAN "bind nothing
  beyond loopback").
- Resource exhaustion: request line/headers are capped by http.server, the session table is bounded (CWE-400).
- Auditing: login success/failure and refused requests are logged with timestamps through ``logging``; tokens and
  cookies are never logged and request paths are sanitized before logging (NIST AU-2, AU-3; CWE-117, CWE-532).

Dependencies: standard library only.
"""
import hmac
import http.server
import json
import logging
import os
import secrets
import threading
import time
from urllib.parse import parse_qs, urlsplit

from . import VERSION, config_view, status_client

log = logging.getLogger("p2pmanager")

STATIC_DIR = os.path.join(os.path.dirname(os.path.abspath(__file__)), "static")
# Allow-list of static files and their content types; nothing else under static/ is served (CWE-22).
STATIC_FILES = {"app.js": "text/javascript; charset=utf-8", "app.css": "text/css; charset=utf-8"}

LOGIN_TOKEN_TTL_S = 120
SESSION_IDLE_S = 12 * 3600
MAX_SESSIONS = 16
COOKIE = "p2pm_session"

# SECURITY: strict CSP: only same-origin script/style/fetch, no inline code, no framing (CWE-79, CWE-1021).
CSP = ("default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; connect-src 'self'; "
       "base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
SECURITY_HEADERS = {
    "Content-Security-Policy": CSP,
    "X-Content-Type-Options": "nosniff",
    "X-Frame-Options": "DENY",
    "Referrer-Policy": "no-referrer",
    "Cache-Control": "no-store",
    "Cross-Origin-Resource-Policy": "same-origin",
    "Cross-Origin-Opener-Policy": "same-origin",
}


def _safe_for_log(s, limit=120):
    """Return ``s`` with non-printable characters replaced and length capped (log injection, CWE-117)."""
    return "".join(c if c.isprintable() else "?" for c in str(s))[:limit]


class Auth:
    """One-time launch tokens and browser sessions, held only in memory.

    Security: tokens and session ids are 256-bit values from ``secrets`` (CSPRNG, CWE-330) and are compared in
    constant time (CWE-208). Launch tokens are single-use and expire after LOGIN_TOKEN_TTL_S. Sessions expire after
    SESSION_IDLE_S of inactivity, and the table is capped (oldest evicted) so it cannot grow without bound.
    """

    def __init__(self):
        self._lock = threading.Lock()
        self._tokens = {}    # token -> expiry (monotonic)
        self._sessions = {}  # session id -> last use (monotonic)

    def new_login_token(self):
        """Create and return a fresh single-use launch token."""
        tok = secrets.token_urlsafe(32)
        with self._lock:
            now = time.monotonic()
            self._tokens = {t: exp for t, exp in self._tokens.items() if exp > now}
            self._tokens[tok] = now + LOGIN_TOKEN_TTL_S
        return tok

    def redeem(self, tok):
        """Consume ``tok``; return a new session id, or None if the token is unknown, used, or expired."""
        if not isinstance(tok, str) or not 16 <= len(tok) <= 128:
            return None
        with self._lock:
            now = time.monotonic()
            match = None
            for t in list(self._tokens):
                # SECURITY: constant-time comparison against every live token (CWE-208).
                if hmac.compare_digest(t.encode(), tok.encode()):
                    match = t
            if match is None or self._tokens.pop(match) <= now:
                return None
            sid = secrets.token_urlsafe(32)
            if len(self._sessions) >= MAX_SESSIONS:
                oldest = min(self._sessions, key=self._sessions.get)
                del self._sessions[oldest]
            self._sessions[sid] = now
            return sid

    def check(self, sid):
        """Return True if ``sid`` is a live session (and refresh its idle timer)."""
        if not isinstance(sid, str) or not sid:
            return False
        with self._lock:
            now = time.monotonic()
            for s, last in list(self._sessions.items()):
                if now - last > SESSION_IDLE_S:
                    del self._sessions[s]
            for s in self._sessions:
                if hmac.compare_digest(s.encode(), sid.encode()):
                    self._sessions[s] = now
                    return True
        return False


class Manager:
    """Holds the manager's state: config path, bound address, auth, and the HTTP server.

    Args:
        config_path (str): node.json to display and to read ``status_listen`` from.
        listen (str): loopback ``host:port`` to bind; port 0 picks a free port.
        status_addr (str|None): override for the node status address (defaults to the config's status_listen).
    Raises:
        ValueError: ``listen`` or ``status_addr`` is not a loopback address.
    """

    def __init__(self, config_path, listen="127.0.0.1:8095", status_addr=None):
        self.config_path = config_path
        host, port = status_client.parse_loopback(listen, allow_port_zero=True)  # SECURITY: refuse non-loopback binds (CWE-668).
        self.status_addr = status_addr
        if status_addr:
            status_client.parse_loopback(status_addr)
        self.auth = Auth()
        self.httpd = (_Server6 if ":" in host else _Server)((host, port), _Handler)
        self.httpd.manager = self
        bound_port = self.httpd.server_address[1]
        hostpart = f"[{host}]" if ":" in host else host
        self.origin = f"http://{hostpart}:{bound_port}"
        # SECURITY: the only Host header values accepted (DNS rebinding defence, CWE-350).
        self.allowed_hosts = {f"{hostpart}:{bound_port}"}
        if host in ("127.0.0.1", "localhost"):
            self.allowed_hosts |= {f"127.0.0.1:{bound_port}", f"localhost:{bound_port}"}
        self._thread = None

    def login_url(self):
        """Return a URL that logs the local browser in once (token valid for 2 minutes, single use)."""
        return f"{self.origin}/login?token={self.auth.new_login_token()}"

    def snapshot(self):
        """Return the combined config + node status snapshot used by the dashboard."""
        cfg = config_view.read(self.config_path)
        addr = self.status_addr or cfg["status_listen"]
        try:
            node = status_client.fetch(addr)
        except ValueError:
            node = {"reachable": False, "healthy": False, "error": "status_listen is not a loopback address",
                    "status": None}
        node["address"] = addr
        return node

    def start(self):
        """Serve in a background thread (used by the tray app and the tests)."""
        self._thread = threading.Thread(target=self.httpd.serve_forever, name="p2pmanager-http", daemon=True)
        self._thread.start()

    def serve_forever(self):
        """Serve in the calling thread until shutdown()."""
        self.httpd.serve_forever()

    def shutdown(self):
        """Stop the server and close its socket."""
        self.httpd.shutdown()
        self.httpd.server_close()


class _Server(http.server.ThreadingHTTPServer):
    daemon_threads = True
    # SECURITY: do not allow another process to bind the same port alongside us on platforms that support it.
    allow_reuse_address = False

    def server_bind(self):
        import socket
        if hasattr(socket, "SO_EXCLUSIVEADDRUSE"):  # Windows: stop port hijacking by other local users.
            self.socket.setsockopt(socket.SOL_SOCKET, socket.SO_EXCLUSIVEADDRUSE, 1)
        super().server_bind()


class _Server6(_Server):
    """Same server on an IPv6 loopback address (``[::1]``)."""
    import socket as _socket
    address_family = _socket.AF_INET6


class _Handler(http.server.BaseHTTPRequestHandler):
    server_version = "p2pmanager"
    sys_version = ""
    protocol_version = "HTTP/1.1"
    timeout = 10  # SECURITY: slow clients cannot hold a thread forever (CWE-400).

    # ---- helpers ----
    @property
    def mgr(self):
        return self.server.manager

    def log_message(self, fmt, *args):
        """Route http.server's access log through logging, sanitized (CWE-117)."""
        log.debug("http %s", _safe_for_log(fmt % args, 200))

    def _send(self, code, body, ctype="application/json; charset=utf-8", extra=None):
        data = body if isinstance(body, bytes) else body.encode("utf-8")
        self.send_response(code)
        for k, v in SECURITY_HEADERS.items():
            self.send_header(k, v)
        self.send_header("Content-Type", ctype)
        self.send_header("Content-Length", str(len(data)))
        for k, v in (extra or {}).items():
            self.send_header(k, v)
        self.end_headers()
        if self.command != "HEAD":
            self.wfile.write(data)

    def _json(self, code, obj):
        self._send(code, json.dumps(obj, separators=(",", ":")))

    def _host_ok(self):
        # SECURITY: exact Host match; a rebinding attacker's page sends its own hostname here (CWE-350).
        return self.headers.get("Host", "") in self.mgr.allowed_hosts

    def _session(self):
        raw = self.headers.get("Cookie", "")
        for part in raw.split(";"):
            name, _, value = part.strip().partition("=")
            if name == COOKIE:
                return value
        return ""

    # ---- methods ----
    def do_GET(self):
        if not self._host_ok():
            log.warning("refused request with unexpected Host header from %s", self.client_address[0])
            return self._send(421, "misdirected request", "text/plain; charset=utf-8")
        url = urlsplit(self.path)
        if url.path == "/login":
            return self._login(url)
        # SECURITY: deny by default; every other route needs a live session (CWE-306, NIST AC-3).
        if not self.mgr.auth.check(self._session()):
            if url.path == "/":
                return self._send(401, _LOGGED_OUT_PAGE, "text/html; charset=utf-8")
            return self._json(401, {"error": "not signed in"})
        if url.path == "/":
            return self._static("index.html", "text/html; charset=utf-8")
        if url.path.startswith("/static/"):
            name = url.path[len("/static/"):]
            if name in STATIC_FILES:  # SECURITY: allow-list, no path joins from user input (CWE-22).
                return self._static(name, STATIC_FILES[name])
            return self._json(404, {"error": "not found"})
        if url.path == "/api/status":
            return self._json(200, self.mgr.snapshot())
        if url.path == "/api/config":
            return self._json(200, config_view.read(self.mgr.config_path))
        if url.path == "/api/about":
            return self._json(200, {"manager_version": VERSION})
        return self._json(404, {"error": "not found"})

    def do_HEAD(self):
        # SECURITY: link previewers and prefetchers send HEAD; they must not burn a one-time sign-in token.
        if urlsplit(self.path).path == "/login":
            return self._refuse_method()
        self.do_GET()

    def _refuse_method(self):
        # SECURITY: no mutation routes exist in this read-only version (NIST AC-6 least functionality, CM-7).
        self._json(405, {"error": "method not allowed"})

    do_POST = do_PUT = do_DELETE = do_PATCH = do_OPTIONS = _refuse_method

    def _login(self, url):
        tok = parse_qs(url.query).get("token", [""])[0]
        sid = self.mgr.auth.redeem(tok)
        if not sid:
            # SECURITY: audit failed sign-in without logging the token (NIST AU-2; CWE-532).
            log.warning("dashboard sign-in refused (unknown, used or expired token) from %s", self.client_address[0])
            return self._send(403, _LOGGED_OUT_PAGE, "text/html; charset=utf-8")
        log.info("dashboard sign-in from %s", self.client_address[0])
        # SECURITY: HttpOnly + SameSite=Strict session cookie; new id on every sign-in (ASVS V3.2, V3.4).
        # Secure is not set because the server is plain HTTP on loopback, which browsers treat as a secure context.
        cookie = f"{COOKIE}={sid}; Path=/; HttpOnly; SameSite=Strict"
        self._send(303, "", "text/plain; charset=utf-8", {"Location": "/", "Set-Cookie": cookie})

    def _static(self, name, ctype):
        with open(os.path.join(STATIC_DIR, name), "rb") as f:
            self._send(200, f.read(), ctype)


_LOGGED_OUT_PAGE = """<!doctype html><html><head><meta charset="utf-8"><title>P2P-AI Node Manager</title></head>
<body><h1>P2P-AI Node Manager</h1><p>This link has expired or was already used. Open the dashboard again from
the tray icon, or restart <code>python -m p2pmanager</code> and open the link it prints.</p></body></html>"""
