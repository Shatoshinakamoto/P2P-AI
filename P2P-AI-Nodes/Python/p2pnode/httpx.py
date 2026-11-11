"""Shared small utilities: HTTP client with optional mTLS / certificate pinning (no third-party deps).

SECURITY: TLS verification is always on for https (CWE-295); optional SHA-256 certificate pin and client
certificate (mTLS) per NODE-SPEC section 10. Response bodies are size-capped (CWE-770).
Optional ``addr_policy`` (NODE-SPEC 10.1): when given, the client resolves the host itself and connects only to
an address the policy allows, so the provider-Ollama client cannot be pointed at metadata or remote hosts (CWE-918).
``AbortableStream`` lets another thread end a streamed request at once (idle work that must yield to real work,
CWE-400); it uses the same connection set-up, so TLS verification, pinning and the address policy still apply.
"""
import hashlib
import http.client
import json
import socket
import ssl
import threading
import urllib.parse

from . import netpolicy

MAX_RESPONSE_BYTES = 64 * 1024 * 1024
#: Longest an AbortableStream waits for the TCP connection (and TLS handshake). A connect cannot be interrupted from
#: another thread, so it is kept short; the client's own timeout applies again once the connection stands.
ABORTABLE_CONNECT_TIMEOUT_S = 5.0


class HttpError(Exception):
    def __init__(self, status, body=b""):
        super().__init__(f"http {status}")
        self.status = status
        self.body = body


def make_ssl_context(tls):
    ctx = ssl.create_default_context(cafile=tls.get("ca_file") or None)
    ctx.minimum_version = ssl.TLSVersion.TLSv1_2
    if tls.get("client_cert_file"):
        ctx.load_cert_chain(tls["client_cert_file"], tls.get("client_key_file") or None)
    return ctx


class Http:
    def __init__(self, base_url, tls=None, timeout=30, addr_policy=None):
        """:param addr_policy: ``None`` (no address filter, e.g. the remote gateway) or the config
        ``ollama_allow_remote`` bool, which turns on the NODE-SPEC 10.1 connect-time address check."""
        u = urllib.parse.urlparse(base_url)
        if u.scheme not in ("http", "https") or not u.hostname:
            raise ValueError("invalid url")
        self.scheme, self.host, self.port = u.scheme, u.hostname, u.port
        self.prefix = u.path.rstrip("/")
        self.timeout = timeout
        self.tls = tls or {}
        self.ctx = make_ssl_context(self.tls) if u.scheme == "https" else None
        self.addr_policy = addr_policy

    def _socket(self, timeout):
        """Return a pre-connected socket that passed the address policy, or None when no policy applies."""
        if self.addr_policy is None:
            return None
        # SECURITY: resolve + check + connect to the same address (CWE-918, CWE-367).
        return netpolicy.connect_checked(self.host, self.port or (443 if self.scheme == "https" else 80),
                                         self.scheme, self.addr_policy, timeout)

    def _conn(self, connect_timeout=None):
        """Open a connection. ``connect_timeout`` (seconds) bounds only the connection set-up; the returned
        connection then uses the client's own timeout. None = the client's timeout for both, connecting lazily."""
        c = self._open(self.timeout if connect_timeout is None else connect_timeout)
        if connect_timeout is not None:
            if c.sock is None:
                c.connect()
            c.timeout = self.timeout
            c.sock.settimeout(self.timeout)
        return c

    def _open(self, timeout):
        if self.scheme == "https":
            c = http.client.HTTPSConnection(self.host, self.port, timeout=timeout, context=self.ctx)
            raw = self._socket(timeout)
            if raw is None:
                c.connect()
            else:
                # SECURITY: TLS still verifies the certificate against the configured host name (CWE-295).
                c.sock = self.ctx.wrap_socket(raw, server_hostname=self.host)
            pin = (self.tls.get("pin_sha256") or "").lower().replace(":", "")
            if pin:
                der = c.sock.getpeercert(binary_form=True)
                if hashlib.sha256(der).hexdigest() != pin:
                    c.close()
                    raise ssl.SSLError("certificate pin mismatch")
            return c
        c = http.client.HTTPConnection(self.host, self.port, timeout=timeout)
        c.sock = self._socket(timeout)  # None => http.client connects itself (no policy)
        return c

    def _send(self, method, path, obj, headers):
        c = self._conn()
        body = None if obj is None else json.dumps(obj).encode()
        h = {"Content-Type": "application/json", "Accept": "application/json"}
        h.update(headers or {})
        c.request(method, self.prefix + path, body=body, headers=h)
        return c, c.getresponse()

    def json(self, method, path, obj=None, headers=None):
        c, r = self._send(method, path, obj, headers)
        try:
            data = r.read(MAX_RESPONSE_BYTES + 1)
            if len(data) > MAX_RESPONSE_BYTES:
                raise HttpError(502, b"response too large")
            if r.status >= 300:
                raise HttpError(r.status, data[:512])
            return json.loads(data) if data.strip() else {}
        finally:
            c.close()

    def stream_lines(self, method, path, obj=None, headers=None):
        """Yield decoded JSON objects from an NDJSON response."""
        c, r = self._send(method, path, obj, headers)
        try:
            if r.status >= 300:
                raise HttpError(r.status, r.read(512))
            while True:
                line = r.readline(MAX_RESPONSE_BYTES)
                if not line:
                    return
                line = line.strip()
                if line:
                    yield json.loads(line)
        finally:
            c.close()


class AbortableStream:
    """One NDJSON request whose reader can be stopped from another thread.

    Iterate it (once) in the thread that reads; call :meth:`abort` from any other thread to end the request at once,
    even while the reader is blocked waiting for the server. After an abort the iteration simply ends (or raises a
    connection error); the caller knows it asked for the abort and must not treat the lines read so far as complete.

    :param http: the :class:`Http` client whose connection settings (TLS, pin, address policy, timeout) are used.
    :param method, path, obj, headers: as for ``Http.stream_lines``.

    Security: stopping works by shutting the socket down, so it never depends on the server sending another byte
    (CWE-400: a silent backend cannot hold the thread). The socket is registered and shut down under one lock, and
    closed under the same lock, so an abort never touches a descriptor that was closed and reused (CWE-362).
    Setting the connection up cannot be interrupted, so it has its own short limit (``ABORTABLE_CONNECT_TIMEOUT_S``).
    """

    def __init__(self, http, method, path, obj=None, headers=None):
        self._http, self._args = http, (method, path, obj, headers)
        self._lock = threading.Lock()
        self._sock = None
        self._aborted = False

    def abort(self):
        """End the request now. Safe to call more than once, before the request started and after it ended."""
        with self._lock:
            self._aborted = True
            if self._sock is not None:
                try:
                    self._sock.shutdown(socket.SHUT_RDWR)  # wakes a reader blocked in recv with end-of-stream
                except OSError:
                    pass  # the peer already closed it

    def __iter__(self):
        method, path, obj, headers = self._args
        with self._lock:
            if self._aborted:
                return
        c = self._http._conn(ABORTABLE_CONNECT_TIMEOUT_S)  # connected here: abort needs the socket from the start
        try:
            with self._lock:
                if self._aborted:
                    return
                # http.client drops its own reference once the response is read to the end of a close-delimited
                # body, so the socket is kept here from the start.
                self._sock = c.sock
            body = None if obj is None else json.dumps(obj).encode()
            h = {"Content-Type": "application/json", "Accept": "application/json"}
            h.update(headers or {})
            c.request(method, self._http.prefix + path, body=body, headers=h)
            r = c.getresponse()
            if r.status >= 300:
                raise HttpError(r.status, r.read(512))
            while True:
                line = r.readline(MAX_RESPONSE_BYTES)
                if not line:
                    return
                line = line.strip()
                if line:
                    yield json.loads(line)
        finally:
            with self._lock:
                self._sock = None
                c.close()
