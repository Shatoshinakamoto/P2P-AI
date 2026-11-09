"""Shared small utilities: HTTP client with optional mTLS / certificate pinning (no third-party deps).

SECURITY: TLS verification is always on for https (CWE-295); optional SHA-256 certificate pin and client
certificate (mTLS) per NODE-SPEC section 10. Response bodies are size-capped (CWE-770).
Optional ``addr_policy`` (NODE-SPEC 10.1): when given, the client resolves the host itself and connects only to
an address the policy allows, so the provider-Ollama client cannot be pointed at metadata or remote hosts (CWE-918).
"""
import hashlib
import http.client
import json
import ssl
import urllib.parse

from . import netpolicy

MAX_RESPONSE_BYTES = 64 * 1024 * 1024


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

    def _socket(self):
        """Return a pre-connected socket that passed the address policy, or None when no policy applies."""
        if self.addr_policy is None:
            return None
        # SECURITY: resolve + check + connect to the same address (CWE-918, CWE-367).
        return netpolicy.connect_checked(self.host, self.port or (443 if self.scheme == "https" else 80),
                                         self.scheme, self.addr_policy, self.timeout)

    def _conn(self):
        if self.scheme == "https":
            c = http.client.HTTPSConnection(self.host, self.port, timeout=self.timeout, context=self.ctx)
            raw = self._socket()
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
        c = http.client.HTTPConnection(self.host, self.port, timeout=self.timeout)
        c.sock = self._socket()  # None => http.client connects itself (no policy)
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
