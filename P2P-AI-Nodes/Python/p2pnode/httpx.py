"""Shared small utilities: HTTP client with optional mTLS / certificate pinning (no third-party deps).

SECURITY: TLS verification is always on for https (CWE-295); optional SHA-256 certificate pin and client
certificate (mTLS) per NODE-SPEC section 10. Response bodies are size-capped (CWE-770).
Optional ``addr_policy`` (NODE-SPEC 10.1): when given, the client resolves the host itself and connects only to
an address the policy allows, so the provider-Ollama client cannot be pointed at metadata or remote hosts (CWE-918).
``AbortableStream`` lets another thread end a streamed request at once (idle work that must yield to real work,
CWE-400); it uses the same connection set-up, so TLS verification, pinning and the address policy still apply.
Its reader waits for the server in short steps and looks at the abort flag between them, because Windows does not
wake a thread blocked in ``recv()`` when another thread shuts the socket down (seen on the PC test machine,
2026-11-12; Linux does wake it).
"""
import hashlib
import hmac
import http.client
import io
import json
import socket
import ssl
import threading
import time
import urllib.parse

from . import breaker as _breaker
from . import netpolicy

MAX_RESPONSE_BYTES = 64 * 1024 * 1024
#: Longest an AbortableStream waits for the TCP connection (and TLS handshake). A connect cannot be interrupted from
#: another thread, so it is kept short; the client's own timeout applies again once the connection stands.
ABORTABLE_CONNECT_TIMEOUT_S = 5.0
#: Longest an AbortableStream's reader waits for the server at a time before it looks at the abort flag again. An
#: abort is therefore seen within this time on every platform, even where shutting the socket down does not wake a
#: blocked read (Windows).
ABORT_POLL_S = 0.1


class HttpError(Exception):
    def __init__(self, status, body=b""):
        super().__init__(f"http {status}")
        self.status = status
        self.body = body


#: pin_sha256 holds the current certificate's pin plus up to three backups (NODE-SPEC section 10).
MAX_PINS = 4


def parse_pins(raw):
    """Parse ``tls.pin_sha256``: empty (no pin) or 1 to :data:`MAX_PINS` SHA-256 digests of the leaf certificate DER
    (64 hex characters, colons allowed), separated by commas. A second pin is a backup, so the next gateway
    certificate can be pinned before the gateway switches to it.

    :param raw: the config string (anything else is an error).
    :returns: a list of lowercase hex digests (empty = no pin).
    :raises ValueError: on a non-string, an empty entry, a malformed digest or too many pins.

    Security: strict format and a bounded count; a bad pin stops start-up instead of being ignored (fail closed,
    CWE-295, CWE-20).
    """
    if raw is None:
        return []
    if not isinstance(raw, str):
        raise ValueError("tls.pin_sha256 must be a string")
    if not raw.strip():
        return []
    parts = raw.split(",")
    if len(parts) > MAX_PINS:
        raise ValueError(f"tls.pin_sha256 holds at most {MAX_PINS} pins (comma-separated)")
    pins = []
    for p in parts:
        pin = p.strip().replace(":", "").lower()
        if len(pin) != 64 or any(ch not in "0123456789abcdef" for ch in pin):
            raise ValueError("tls.pin_sha256 must be a 32-byte SHA-256 hex digest, or several separated by commas")
        pins.append(pin)
    return pins


def make_ssl_context(tls):
    ctx = ssl.create_default_context(cafile=tls.get("ca_file") or None)
    ctx.minimum_version = ssl.TLSVersion.TLSv1_2
    if tls.get("client_cert_file"):
        ctx.load_cert_chain(tls["client_cert_file"], tls.get("client_key_file") or None)
    return ctx


class Http:
    def __init__(self, base_url, tls=None, timeout=30, addr_policy=None, breaker=None, dial=None):
        """:param dial: ``None``, or a loopback ``(host, port)`` (config ``gateway_dial``) the TCP connection goes to
            instead of the URL's host, for a local forwarder such as ``p2preach dial``. TLS still verifies the URL's host
            name, CA and pins, so the forwarder only carries encrypted bytes (CWE-295, CWE-319).
        :param addr_policy: ``None`` (no address filter, e.g. the remote gateway) or the config
        ``ollama_allow_remote`` bool, which turns on the NODE-SPEC 10.1 connect-time address check.
        :param breaker: a ``breaker.Breaker`` shared by the provider-Ollama clients: connects fail at once while it is
            open, and a failed connect opens it (only used together with ``addr_policy``)."""
        u = urllib.parse.urlparse(base_url)
        if u.scheme not in ("http", "https") or not u.hostname:
            raise ValueError("invalid url")
        self.scheme, self.host, self.port = u.scheme, u.hostname, u.port
        self.prefix = u.path.rstrip("/")
        self.timeout = timeout
        self.tls = tls or {}
        self.pins = parse_pins(self.tls.get("pin_sha256"))  # SECURITY: validated once, before any connection
        self.ctx = make_ssl_context(self.tls) if u.scheme == "https" else None
        self.addr_policy = addr_policy
        self.breaker = breaker
        if dial is not None and (u.scheme != "https" or addr_policy is not None):
            raise ValueError("dial needs an https URL and no address policy")
        self.dial = dial

    def _socket(self, timeout):
        """Return a pre-connected socket that passed the address policy, or None when no policy applies."""
        if self.dial is not None:
            # SECURITY: a loopback forwarder only (checked by config.parse_dial); TLS runs end to end over it.
            return socket.create_connection(self.dial, timeout=timeout)
        if self.addr_policy is None:
            return None
        if self.breaker is not None and self.breaker.is_open():
            raise _breaker.BackendDown()  # SECURITY: fail fast while the backend is unreachable (CWE-400)
        # SECURITY: resolve + check + connect to the same address (CWE-918, CWE-367).
        try:
            s = netpolicy.connect_checked(self.host, self.port or (443 if self.scheme == "https" else 80),
                                          self.scheme, self.addr_policy, timeout)
        except netpolicy.PolicyError:
            raise  # a refused address is a configuration fault, not an outage
        except OSError:
            if self.breaker is not None:
                self.breaker.trip()
            raise
        if self.breaker is not None:
            self.breaker.ok()
        return s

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
            if self.pins:
                # SECURITY: checked after the handshake verified chain and host name; the leaf must match one of
                # the pins, current or backup (CWE-295). Constant-time compare per pin.
                der = c.sock.getpeercert(binary_form=True)
                got = hashlib.sha256(der).hexdigest()
                if not any(hmac.compare_digest(got, pin) for pin in self.pins):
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

    def json(self, method, path, obj=None, headers=None, limit=MAX_RESPONSE_BYTES):
        """Send a JSON request and decode the JSON answer.

        :param limit: the largest answer read, in bytes (default 64 MiB); a larger one is an error (CWE-400).
        """
        c, r = self._send(method, path, obj, headers)
        try:
            data = r.read(limit + 1)
            if len(data) > limit:
                raise HttpError(502, b"response too large")
            if r.status >= 300:
                raise HttpError(r.status, data[:512])
            return json.loads(data) if data.strip() else {}
        finally:
            c.close()

    def download(self, path, headers, limit, timeout):
        """GET ``path`` and return ``(status, body, retry_after)``; the body is at most ``limit + 1`` bytes.

        For a large file: ``timeout`` (seconds) replaces the client's default for this one request. A caller that
        gets ``limit + 1`` bytes knows the server sent more than it may. A non-2xx body is read up to 64 KiB and
        dropped. ``retry_after`` is the Retry-After header (str, or "").
        Security: bounded read (CWE-400, CWE-770); the same TLS verification, pinning and address policy as every
        other request (CWE-295); no redirects are followed (http.client never follows them).
        """
        c = self._open(timeout)
        try:
            h = {"Accept": "application/octet-stream"}
            h.update(headers or {})
            c.request("GET", self.prefix + path, headers=h)
            r = c.getresponse()
            if r.status != 200:
                r.read(64 << 10)
                return r.status, b"", r.getheader("Retry-After") or ""
            return r.status, r.read(limit + 1), ""
        finally:
            c.close()

    def upload(self, path, headers, data, timeout):
        """POST ``data`` (bytes) to ``path`` as ``application/octet-stream``; return ``(status, body, retry_after)``.

        For a delta upload of one changed file: ``timeout`` (seconds) replaces the client's default for this request.
        The answer is read up to 64 KiB (CWE-400). Security: the same TLS verification, pinning and address policy as
        every other request (CWE-295); no redirects are followed.
        """
        c = self._open(timeout)
        try:
            h = {"Content-Type": "application/octet-stream", "Accept": "application/json"}
            h.update(headers or {})
            c.request("POST", self.prefix + path, body=data, headers=h)
            r = c.getresponse()
            return r.status, r.read(64 << 10), r.getheader("Retry-After") or ""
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


class _PollingReader(io.RawIOBase):
    """Raw reader for an AbortableStream's response that waits for data in ``ABORT_POLL_S`` steps.

    :param sock: the connected socket (plain or TLS) whose timeout is already ``ABORT_POLL_S``.
    :param aborted: callable that returns True once the stream was aborted.
    :param idle_s: longest silence accepted from the server (the client's own timeout); then ``TimeoutError``.

    Security: an abort is seen within ``ABORT_POLL_S`` whatever the server does and whether or not the platform
    wakes a blocked read on shutdown, so a silent backend cannot hold the reading thread (CWE-400). A step that
    ends without data is not an error for the layers above, so their partial state (a half-read line or chunk) is
    never lost; only the idle limit or the abort ends the read.
    """

    def __init__(self, sock, aborted, idle_s):
        super().__init__()
        self._sock, self._aborted, self._idle_s = sock, aborted, idle_s

    def readable(self):
        return True

    def readinto(self, b):
        start = time.monotonic()
        while True:
            if self._aborted():
                raise ConnectionAbortedError("aborted")
            try:
                return self._sock.recv_into(b)
            except (socket.timeout, InterruptedError):  # socket.timeout is TimeoutError on Python 3.10+
                if time.monotonic() - start >= self._idle_s:
                    raise TimeoutError("backend idle") from None


class _ResponseSocket:
    """What ``http.client.HTTPResponse`` needs from a socket: ``makefile()``, here over a :class:`_PollingReader`.

    ``close()`` does nothing: http.client calls it on the connection while the response may still be read, and the
    real socket is closed by AbortableStream itself, under its lock (CWE-362).
    """

    def __init__(self, reader):
        self._reader = reader

    def makefile(self, mode="rb", *args, **kwargs):
        return io.BufferedReader(self._reader)

    def close(self):
        pass


class AbortableStream:
    """One NDJSON request whose reader can be stopped from another thread.

    Iterate it (once) in the thread that reads; call :meth:`abort` from any other thread to end the request at once,
    even while the reader is waiting for the server. After an abort the iteration simply ends, whatever error the
    abort caused in the read; the caller knows it asked for the abort and must not treat the lines read so far as
    complete.

    :param http: the :class:`Http` client whose connection settings (TLS, pin, address policy, timeout) are used.
    :param method, path, obj, headers: as for ``Http.stream_lines``.

    Security: stopping never depends on the server sending another byte (CWE-400: a silent backend cannot hold the
    thread). The abort shuts the socket down, which wakes a blocked read at once on Linux and tells the backend to
    stop; and the reader waits in ``ABORT_POLL_S`` steps and looks at the abort flag between them, which also works
    where a shutdown does not wake the read (Windows). The socket is registered and shut down under one lock, and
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
                    # Wakes a reader blocked in recv at once on Linux and sends the backend a FIN so it can stop
                    # generating; on Windows the reader sees the flag at its next ABORT_POLL_S step instead.
                    self._sock.shutdown(socket.SHUT_RDWR)
                except OSError:
                    pass  # the peer already closed it

    def _is_aborted(self):
        with self._lock:
            return self._aborted

    def __iter__(self):
        method, path, obj, headers = self._args
        with self._lock:
            if self._aborted:
                return
        c = self._http._conn(ABORTABLE_CONNECT_TIMEOUT_S)  # connected here: abort needs the socket from the start
        raw = c.sock
        try:
            with self._lock:
                if self._aborted:
                    return
                # http.client drops its own reference once the response is read to the end of a close-delimited
                # body, so the socket is kept here from the start.
                self._sock = raw
            body = None if obj is None else json.dumps(obj).encode()
            h = {"Content-Type": "application/json", "Accept": "application/json"}
            h.update(headers or {})
            c.request(method, self._http.prefix + path, body=body, headers=h)
            # SECURITY: from here every read of the response waits at most ABORT_POLL_S before it looks at the abort
            # flag; the client's own timeout still bounds how long the server may stay silent (CWE-400).
            raw.settimeout(ABORT_POLL_S)
            c.sock = _ResponseSocket(_PollingReader(raw, self._is_aborted, self._http.timeout))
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
        except Exception:
            if self._is_aborted():
                # The caller asked for the end. What the abort did to the read (a reset connection, a cut chunk,
                # a half line) is its consequence, not a backend fault, and differs by platform.
                return
            raise
        finally:
            with self._lock:
                self._sock = None
                c.close()
                raw.close()
