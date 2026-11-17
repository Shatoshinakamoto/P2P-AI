"""Loopback HTTP server that serves the node dashboard to the local browser.

Routes (all but /login need a session):
- ``GET /login?token=<one-time token>``: exchanges a one-time launch token for a session cookie, then redirects to /.
- ``GET /``, ``GET /static/<file>``: the dashboard page and its script, stylesheet and logo.
- ``GET /api/session``: the session's CSRF token (needed for every POST).
- ``GET /api/status``: sanitized node health + status snapshot, plus the supervised process state.
- ``GET /api/config``: redacted node.json view and the editable-field definitions.
- ``GET /api/logs?after=N``: the supervised node's recent output lines.
- ``POST /api/node/start``, ``POST /api/node/stop``: start or stop the node this manager supervises.
- ``POST /api/config``: change editable node.json settings (allow-listed, validated, atomic write).
- ``POST /api/enroll-token``: store the gateway enrollment token in its own owner-only file.

Trust boundaries and threats (STRIDE):
- Other local users / processes can connect to 127.0.0.1 (Spoofing, Information disclosure, Elevation): every route
  except /login requires a session cookie that only the person who launched the manager can obtain, because the
  launch token is printed to their own console (or handed to their browser by the tray app) and is single-use with
  a 2-minute lifetime (NIST IA-2, AC-3; CWE-306).
- Web pages in the same browser (CSRF, DNS rebinding): the ``Host`` header must be exactly the bound loopback
  address (CWE-350); the cookie is ``SameSite=Strict`` and ``HttpOnly``; every POST also needs an ``Origin`` equal
  to this server, ``Content-Type: application/json`` (which forces a CORS preflight that this server never
  approves) and the per-session ``X-P2PM-CSRF`` token (synchronizer token), compared in constant time
  (CWE-352, ASVS V3.4, V4.2.2, V13.2).
- What the browser can change is limited: start/stop of a command fixed at launch, an allow-list of config keys,
  and the token file content. It cannot choose a program, a file path or the status address (CWE-78, CWE-915).
- XSS (Tampering): strict Content-Security-Policy with no inline script, and the page renders data with
  ``textContent`` only (CWE-79, ASVS V14.4).
- Network exposure: the server refuses to bind anything but a loopback address (CWE-668).
- Resource exhaustion: request bodies over 64 KiB are refused before reading, the session table is bounded, log
  lines are capped (CWE-400, CWE-770).
- Auditing: sign-in, refused requests, node start/stop, config changes (key names only) and token changes are
  logged with timestamps; tokens, cookies and setting values are never logged (NIST AU-2, AU-3, AU-12; CWE-117,
  CWE-532).

Dependencies: standard library only.
"""
import hmac
import http.server
import json
import logging
import os
import re
import secrets
import socket
import threading
import time
from urllib.parse import parse_qs, urlsplit

from . import VERSION, config_edit, config_view, status_client

log = logging.getLogger("p2pmanager")

STATIC_DIR = os.path.join(os.path.dirname(os.path.abspath(__file__)), "static")
# Allow-list of static files and their content types; nothing else under static/ is served (CWE-22).
STATIC_FILES = {"app.js": "text/javascript; charset=utf-8", "app.css": "text/css; charset=utf-8",
                # The P2P-AI logo with the Node badge: tab icon and header mark (built by branding/make_icons.py).
                "logo-node.png": "image/png"}

LOGIN_TOKEN_TTL_S = 120
SESSION_IDLE_S = 12 * 3600
MAX_SESSIONS = 16
COOKIE = "p2pm_session"
CSRF_HEADER = "X-P2PM-CSRF"
_INT_PARAM = re.compile(r"-?[0-9]{1,12}")  # ASCII digits only (str.isdigit also accepts other scripts' digits)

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
    """One-time launch tokens and browser sessions (each with its own CSRF token), held only in memory.

    Security: tokens, session ids and CSRF tokens are 256-bit values from ``secrets`` (CSPRNG, CWE-330) and are
    compared in constant time (CWE-208). Launch tokens are single-use and expire after LOGIN_TOKEN_TTL_S. Sessions
    expire after SESSION_IDLE_S of inactivity, and the table is capped (oldest evicted) so it cannot grow without
    bound.
    """

    def __init__(self):
        self._lock = threading.Lock()
        self._tokens = {}    # token -> expiry (monotonic)
        self._sessions = {}  # session id -> {"last": monotonic, "csrf": str}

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
                oldest = min(self._sessions, key=lambda s: self._sessions[s]["last"])
                del self._sessions[oldest]
            self._sessions[sid] = {"last": now, "csrf": secrets.token_urlsafe(32)}
            return sid

    def _find(self, sid):
        """Return the live session record for ``sid`` (refreshing it) or None. Caller holds the lock."""
        now = time.monotonic()
        for s, rec in list(self._sessions.items()):
            if now - rec["last"] > SESSION_IDLE_S:
                del self._sessions[s]
        for s, rec in self._sessions.items():
            if hmac.compare_digest(s.encode(), sid.encode()):
                rec["last"] = now
                return rec
        return None

    def check(self, sid):
        """Return True if ``sid`` is a live session (and refresh its idle timer)."""
        if not isinstance(sid, str) or not sid:
            return False
        with self._lock:
            return self._find(sid) is not None

    def csrf_token(self, sid):
        """Return the CSRF token of the live session ``sid`` (or None)."""
        if not isinstance(sid, str) or not sid:
            return None
        with self._lock:
            rec = self._find(sid)
            return rec["csrf"] if rec else None

    def check_csrf(self, sid, presented):
        """Return True if ``presented`` equals the session's CSRF token (constant time)."""
        expected = self.csrf_token(sid)
        if not expected or not isinstance(presented, str) or not presented:
            return False
        return hmac.compare_digest(expected.encode(), presented.encode())


class Manager:
    """Holds the manager's state: config path, bound address, auth, the optional node supervisor, the HTTP server.

    Args:
        config_path (str): node.json to display, edit, and read ``status_listen`` from.
        listen (str): loopback ``host:port`` to bind; port 0 picks a free port.
        status_addr (str|None): override for the node status address (defaults to the config's status_listen).
        node (supervisor.NodeProcess|None): the node process to start/stop; None disables those routes.
    Raises:
        ValueError: ``listen`` or ``status_addr`` is not a loopback address.
        OSError: the address cannot be bound.
    """

    def __init__(self, config_path, listen="127.0.0.1:8095", status_addr=None, node=None):
        self.config_path = os.path.abspath(config_path)
        host, port = status_client.parse_loopback(listen, allow_port_zero=True)  # SECURITY: loopback only (CWE-668)
        self.status_addr = status_addr
        if status_addr:
            status_client.parse_loopback(status_addr)
        self.node = node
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
        # SECURITY: the only Origin header values accepted on POST (CWE-352).
        self.allowed_origins = {"http://" + h for h in self.allowed_hosts}
        self._thread = None

    def login_url(self):
        """Return a URL that logs the local browser in once (token valid for 2 minutes, single use)."""
        return f"{self.origin}/login?token={self.auth.new_login_token()}"

    def snapshot(self):
        """Return the combined node status snapshot used by the dashboard (plus the supervised process state)."""
        cfg = config_view.read(self.config_path)
        addr = self.status_addr or cfg["status_listen"]
        try:
            node = status_client.fetch(addr)
        except ValueError:
            node = {"reachable": False, "healthy": False, "error": "status_listen is not a loopback address",
                    "status": None}
        node["address"] = addr
        node["process"] = self.node.state() if self.node else None
        return node

    def start(self):
        """Serve in a background thread (used by the tray app and the tests)."""
        self._thread = threading.Thread(target=self.httpd.serve_forever, name="p2pmanager-http", daemon=True)
        self._thread.start()

    def serve_forever(self):
        """Serve in the calling thread until shutdown()."""
        self.httpd.serve_forever()

    def shutdown(self):
        """Stop the server and close its socket. The caller stops the node separately if it wants to."""
        self.httpd.shutdown()
        self.httpd.server_close()


class _Server(http.server.ThreadingHTTPServer):
    daemon_threads = True
    # SECURITY: do not allow another process to bind the same port alongside us on platforms that support it.
    allow_reuse_address = False

    def server_bind(self):
        if hasattr(socket, "SO_EXCLUSIVEADDRUSE"):  # Windows: stop port hijacking by other local users.
            self.socket.setsockopt(socket.SOL_SOCKET, socket.SO_EXCLUSIVEADDRUSE, 1)
        super().server_bind()


class _Server6(_Server):
    """Same server on an IPv6 loopback address (``[::1]``)."""
    address_family = socket.AF_INET6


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
        if self.close_connection:
            self.send_header("Connection", "close")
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

    # ---- GET ----
    def do_GET(self):
        if not self._host_ok():
            log.warning("refused request with unexpected Host header from %s", self.client_address[0])
            return self._send(421, "misdirected request", "text/plain; charset=utf-8")
        url = urlsplit(self.path)
        if url.path == "/login":
            return self._login(url)
        sid = self._session()
        # SECURITY: deny by default; every other route needs a live session (CWE-306, NIST AC-3).
        if not self.mgr.auth.check(sid):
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
        if url.path == "/api/session":
            return self._json(200, {"csrf": self.mgr.auth.csrf_token(sid),
                                    "can_control_node": self.mgr.node is not None})
        if url.path == "/api/status":
            return self._json(200, self.mgr.snapshot())
        if url.path == "/api/config":
            view = config_view.read(self.mgr.config_path)
            view["editable"] = config_edit.schema()
            return self._json(200, view)
        if url.path == "/api/logs":
            if self.mgr.node is None:
                return self._json(200, {"next": -1, "lines": []})
            raw = parse_qs(url.query).get("after", ["-1"])[0]
            # SECURITY: strict integer parse with bounds; anything else means "from the start" (CWE-20).
            after = int(raw) if _INT_PARAM.fullmatch(raw) else -1
            return self._json(200, self.mgr.node.logs(after))
        if url.path == "/api/about":
            return self._json(200, {"manager_version": VERSION})
        return self._json(404, {"error": "not found"})

    def do_HEAD(self):
        # SECURITY: link previewers and prefetchers send HEAD; they must not burn a one-time sign-in token.
        if urlsplit(self.path).path == "/login":
            return self._refuse_method()
        self.do_GET()

    # ---- POST ----
    def _drain_small_body(self):
        """Read and drop a refused request's body when it is small, before the answer is sent.

        Closing a socket that still holds unread request bytes makes the OS reset the connection, and on Windows
        the client then loses the refusal itself (WinError 10053, seen in the PC batch rd45, 2026-11-14). Only a
        declared body within the normal 64 KiB limit is read, with a short timeout, so a refusal still costs at
        most that much (CWE-400); a larger or missing length is left unread and the connection is closed anyway.
        """
        length = self.headers.get("Content-Length", "")
        if not length.isdigit() or len(length) > 9 or int(length) > config_edit.MAX_BODY_BYTES:
            return
        try:
            self.connection.settimeout(2)
            self.rfile.read(int(length))
        except OSError:
            pass  # the client went away or was slow; the refusal is still sent if it can be

    def do_POST(self):
        # An early refusal never reuses this connection (request smuggling, CWE-444). Its small body is drained
        # first (_drain_small_body) so the client reliably receives the refusal.
        self.close_connection = True
        if not self._host_ok():
            log.warning("refused POST with unexpected Host header from %s", self.client_address[0])
            self._drain_small_body()
            return self._send(421, "misdirected request", "text/plain; charset=utf-8")
        sid = self._session()
        if not self.mgr.auth.check(sid):
            self._drain_small_body()
            return self._json(401, {"error": "not signed in"})
        # SECURITY: CSRF defence in depth: exact Origin, JSON content type (forces a preflight this server never
        # approves), and the per-session synchronizer token (CWE-352, ASVS V4.2.2).
        if self.headers.get("Origin", "") not in self.mgr.allowed_origins:
            log.warning("refused POST with missing or foreign Origin from %s", self.client_address[0])
            self._drain_small_body()
            return self._json(403, {"error": "bad origin"})
        if self.headers.get("Content-Type", "").split(";")[0].strip().lower() != "application/json":
            self._drain_small_body()
            return self._json(415, {"error": "content type must be application/json"})
        if not self.mgr.auth.check_csrf(sid, self.headers.get(CSRF_HEADER, "")):
            log.warning("refused POST with bad CSRF token from %s", self.client_address[0])
            self._drain_small_body()
            return self._json(403, {"error": "bad csrf token"})
        body = self._read_json()
        if body is None:
            return  # _read_json already answered
        path = urlsplit(self.path).path
        if path in ("/api/node/start", "/api/node/stop"):
            return self._node_action(path.rsplit("/", 1)[1])
        if path == "/api/config":
            return self._edit_config(body)
        if path == "/api/enroll-token":
            return self._enroll_token(body)
        return self._json(404, {"error": "not found"})

    def _read_json(self):
        """Read and parse a JSON object body of at most 64 KiB; answer the error and return None on failure."""
        length = self.headers.get("Content-Length", "")
        if not length.isdigit() or len(length) > 9:
            self._json(411, {"error": "content length required"})
            return None
        n = int(length)
        if n > config_edit.MAX_BODY_BYTES:
            # SECURITY: refuse before reading so a huge body costs nothing (CWE-400, CWE-770).
            self.close_connection = True
            self._json(413, {"error": "request too large"})
            return None
        try:
            obj = json.loads(self.rfile.read(n).decode("utf-8") or "{}")
        except (UnicodeDecodeError, ValueError):
            self._json(400, {"error": "body must be JSON"})
            return None
        if not isinstance(obj, dict):
            self._json(400, {"error": "body must be a JSON object"})
            return None
        return obj

    def _node_action(self, action):
        if self.mgr.node is None:
            return self._json(409, {"error": "this manager was started without node control"})
        ok, msg = self.mgr.node.start() if action == "start" else self.mgr.node.stop()
        log.info("node %s requested from the dashboard: %s", action, msg)  # NIST AU-2 audit event
        return self._json(200 if ok else 409, {"ok": ok, "message": msg, "process": self.mgr.node.state()})

    def _edit_config(self, body):
        try:
            changed = config_edit.update_config(self.mgr.config_path, body.get("changes"))
        except config_edit.EditError as e:
            return self._json(400, {"error": str(e)})
        except OSError:
            return self._json(500, {"error": "could not write the config file"})
        # SECURITY: audit the key names only, never the values (CWE-532).
        log.info("config updated from the dashboard: %s", ", ".join(changed))
        running = bool(self.mgr.node and self.mgr.node.state()["running"])
        return self._json(200, {"ok": True, "changed": changed, "restart_needed": running})

    def _enroll_token(self, body):
        try:
            name = config_edit.set_enroll_token(self.mgr.config_path, body.get("token"))
        except config_edit.EditError as e:
            return self._json(400, {"error": str(e)})
        except OSError:
            return self._json(500, {"error": "could not write the token file"})
        log.info("enrollment token file updated from the dashboard")  # never the token itself (CWE-532)
        running = bool(self.mgr.node and self.mgr.node.state()["running"])
        return self._json(200, {"ok": True, "enroll_token_file": name, "restart_needed": running})

    def _refuse_method(self):
        # SECURITY: only GET/HEAD/POST exist (NIST CM-7 least functionality).
        self._json(405, {"error": "method not allowed"})

    do_PUT = do_DELETE = do_PATCH = do_OPTIONS = _refuse_method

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
