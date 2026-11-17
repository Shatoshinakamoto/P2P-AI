"""reach_quic.py: the Python node's direct QUIC path to a gateway through both NATs (ADR-026 phase 2b, part 2).

Where it fits: part 1 (reach.py) carries the node's gateway connection through a relay. This module adds what
``p2preach dial --punch`` does in Go (P2P-AI-Nodes/Go/internal/reach/punch.go): after the first relayed connection it
punches a UDP path to the gateway's agent in the background; new connections then use QUIC streams on that path and the
relay stays the fallback. Without any relay (rendezvous only) the direct path is the only one. The wire format is the
Go agent's, byte for byte:

    node --TLS--> relay  "PUNCH <gateway id>\\n" then {"t":"offer","nonce":<64 hex>,"cands":[ip:port...]}\\n
    relay -> node         {"t":"answer","peer":[...],"cands":[...],"cert":<b64 DER>,"public_key":<b64>,"sig":<b64>}\\n
    or HTTPS POST <rendezvous>/v1/reach/connect {"v":1,"gateway_id","nonce","cands"} -> {"answer":{...}}
    both sides send 1-byte probes; the node opens QUIC (TLS 1.3, ALPN "p2preach/1") to the gateway's candidates
    each TCP connection = one QUIC stream: a 2-byte big-endian port, then the node's own TLS end to end

One UDP socket carries STUN, probes and QUIC, so the mapping STUN reports is the one the gateway punches through.

Inputs / trust boundaries: the relay and rendezvous are semi-trusted (verified TLS, but they may lie); the gateway's
answer is trusted only after its Ed25519 signature and certificate are checked against the gateway id the node was
asked to reach (the id is the hash of the gateway key, so it pins the key). Datagrams from anyone else are dropped.
Outputs: QUIC streams spliced to local loopback connections; log lines with gateway id, outcome and timings, never an
address (CWE-532).

Security controls (docs/features/nat-traversal-design.md section 5.1, same as the Go agent):
  - R1, CWE-290, CWE-345, CWE-295: the answer must be signed by the key whose hash is the gateway id, over the node's
    fresh nonce, the gateway id, both candidate lists and the SHA-256 of the QUIC certificate; the certificate must hold
    that same key. QUIC's TLS 1.3 handshake then verifies that certificate as the only trusted root with the relay name
    as server name, and the node checks after the handshake that the peer presented exactly the signed certificate.
    Verification is never off. Inside QUIC the node's own TLS, CA, pins and enrollment run unchanged (R2).
  - R4, CWE-406, CWE-918: at most 8 candidates, canonical text, never unspecified, multicast, link-local (metadata) or
    loopback (tests only); private candidates are probed only when both sides show the same single public address
    (the same NAT); probes are 1-byte datagrams, 12 per candidate over 3 s; a failed punch waits 2 minutes.
  - R6, CWE-400, CWE-770: an 8 s limit on a whole punch, a 2048-byte answer line, an 8 KiB rendezvous answer, a 5 s
    stream open, QUIC idle timeout 60 s with a keepalive every 15 s, at most 1 MiB queued per stream before reading
    pauses. STUN answers are taken only for our own random transaction ids (CWE-345).
  - Fail safe: any failure leaves the relay path in use; nothing falls back to unencrypted or unverified transport.
  - FIPS note: TLS 1.3 inside QUIC with AES-GCM; Ed25519 is allowed by FIPS 186-5; aioquic's crypto is `cryptography`
    (OpenSSL), not a home-made implementation.

Dependencies: aioquic 1.8.0 (RFC 9000/9001 QUIC, BSD-3, maintained; chosen in the design, section 9, so that no QUIC
or TLS code is written here; checked 2026-11-17 on OSV.dev with its dependencies, none affected, and not in CISA KEV
2026.11.13), and the `cryptography` package the node already uses. aioquic is optional: without it the node stays on
the relay path and says so once in its log.
"""
import asyncio
import base64
import concurrent.futures
import hashlib
import http.client
import ipaddress
import json
import logging
import os
import secrets
import socket
import ssl
import struct
import threading
import time

from cryptography import x509
from cryptography.exceptions import InvalidSignature
from cryptography.hazmat.primitives import serialization
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PublicKey

from . import reach

try:  # optional dependency (requirements-punch.txt)
    from aioquic.asyncio.protocol import QuicConnectionProtocol
    from aioquic.quic.configuration import QuicConfiguration
    HAVE_AIOQUIC = True
except ImportError:  # pragma: no cover - exercised where aioquic is not installed
    QuicConnectionProtocol, QuicConfiguration = object, None
    HAVE_AIOQUIC = False

log = logging.getLogger("p2pnode.reach")
# aioquic logs connection ids at INFO for every packet event; only its warnings matter here.
logging.getLogger("quic").setLevel(logging.WARNING)

PUNCH_SIG_PREFIX = "P2PREACH-PUNCH-V1\n"
QUIC_ALPN = "p2preach/1"
MAX_CANDS = 8
PROBE_ROUNDS = 12
PROBE_EVERY_S = 0.25
STUN_WAIT_S = 2.0
PUNCH_TIMEOUT_S = 8.0
RETRY_AFTER_S = 120.0
STREAM_OPEN_S = 5.0
KEEPALIVE_S = 15.0
IDLE_TIMEOUT_S = 60.0
MAX_MSG = 2048  # one control message line (relayproto.go maxMsg)
MAX_RV_ANSWER = 8192
MAX_QUEUED = 1 << 20  # bytes queued on one QUIC stream before the local side is read again

_STUN_MAGIC = 0x2112A442
_PRIVATE4 = [ipaddress.ip_network(n) for n in ("10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "100.64.0.0/10")]
_PRIVATE6 = ipaddress.ip_network("fc00::/7")


# ---- candidates (the same rules as punch.go) ------------------------------------------------------------------------

def _unmap(ip):
    return ip.ipv4_mapped if isinstance(ip, ipaddress.IPv6Address) and ip.ipv4_mapped else ip


def cand_allowed(ip, allow_loopback=False):
    """May this address be offered, accepted or probed? Never unspecified, multicast or link-local (cloud metadata),
    never loopback outside tests (CWE-918, CWE-406)."""
    ip = _unmap(ip)
    if ip.is_unspecified or ip.is_multicast or ip.is_link_local:
        return False
    return allow_loopback or not ip.is_loopback


def is_host_cand(ip):
    """A private (LAN) address: RFC 1918, CGNAT, unique-local IPv6 or loopback, as Go's isHostCand."""
    ip = _unmap(ip)
    if ip.is_loopback:
        return True
    if isinstance(ip, ipaddress.IPv4Address):
        return any(ip in n for n in _PRIVATE4)
    return ip in _PRIVATE6


def cand_text(ip, port):
    """The canonical ``ip:port`` text Go's netip.AddrPort.String prints (IPv6 in brackets, compressed)."""
    return f"[{ip}]:{port}" if isinstance(ip, ipaddress.IPv6Address) else f"{ip}:{port}"


def parse_cand(s):
    """``(ip, port)`` for a canonical candidate text, or raise ValueError."""
    if not isinstance(s, str) or len(s) > 64:
        raise ValueError("bad candidate")
    host, sep, port = s.rpartition(":")
    if not sep or not port.isdigit() or len(port) > 5:
        raise ValueError("bad candidate")
    ip = ipaddress.ip_address(host[1:-1] if host.startswith("[") and host.endswith("]") else host)
    p = int(port)
    # SECURITY: canonical text only, so a signature has one meaning (CWE-347); port 0 is not a destination.
    if cand_text(ip, p) != s or not 1 <= p <= 65535:
        raise ValueError("bad candidate")
    return ip, p


def parse_cands(items, allow_loopback=False):
    """Check a candidate list: 1 to 8 canonical, distinct, allowed ``ip:port`` texts. Raises ValueError."""
    if not isinstance(items, list) or not 1 <= len(items) <= MAX_CANDS:
        raise ValueError("1 to 8 candidates")
    out = []
    for s in items:
        ip, p = parse_cand(s)
        if not cand_allowed(ip, allow_loopback) or (ip, p) in out:
            raise ValueError("bad candidate")
        out.append((ip, p))
    return out


def _public_ips(cands):
    out = []
    for ip, _ in cands:
        u = _unmap(ip)
        if not is_host_cand(u) and u not in out:
            out.append(u)
    return out


def punch_targets(peer, mine, allow_loopback=False):
    """The peer candidates this side may probe and dial: every public one, and private ones only when both sides show
    the same single public address (the same NAT). Security: no spraying at someone's LAN (R4)."""
    pp, mp = _public_ips(peer), _public_ips(mine)
    same_nat = len(pp) == 1 and len(mp) == 1 and pp[0] == mp[0]
    return [(ip, p) for ip, p in peer if not is_host_cand(ip) or same_nat or allow_loopback]


def punch_payload(nonce, gateway_id, peer, cands, cert_der):
    """The signed text of a punch answer (punch.go punchPayload)."""
    return (PUNCH_SIG_PREFIX + nonce + "\n" + gateway_id + "\n" + ",".join(peer) + "\n" + ",".join(cands) + "\n"
            + hashlib.sha256(cert_der).hexdigest()).encode()


def _b64(v, n=None):
    """Strict base64: canonical text only (no second spelling of the same key), optional exact length."""
    if not isinstance(v, str):
        raise ValueError("bad base64")
    b = base64.b64decode(v, validate=True)
    if base64.b64encode(b).decode() != v or (n is not None and len(b) != n):
        raise ValueError("bad base64")
    return b


def check_answer(m, gateway_id, nonce, offered, allow_loopback=False):
    """Verify a gateway's punch answer for ``gateway_id``; return ``(candidates, certificate DER)``.

    :param m: the decoded answer (dict). :param offered: the candidate texts this node offered.
    :raises ValueError: on any mismatch; nothing in the answer is used before every check passed.

    Security (R1, CWE-290, CWE-345, CWE-347): id = SHA-256(key)[:20]; the signature covers this node's nonce; the
    gateway saw only candidates this node offered (a relay may drop some, never add); the certificate holds the key.
    """
    if not isinstance(m, dict) or m.get("t") != "answer":
        raise ValueError("bad punch answer")
    try:
        pub = _b64(m.get("public_key"), 32)
        sig = _b64(m.get("sig"), 64)
        der = _b64(m.get("cert"))
    except ValueError as e:
        raise ValueError("bad punch answer") from e
    peer, cands = m.get("peer") or [], m.get("cands")
    if not der or not isinstance(peer, list) or not all(isinstance(p, str) for p in peer) or \
            not isinstance(cands, list) or not all(isinstance(c, str) for c in cands):
        raise ValueError("bad punch answer")
    if hashlib.sha256(pub).hexdigest()[:40] != gateway_id:
        raise ValueError("bad punch answer")
    try:
        Ed25519PublicKey.from_public_bytes(pub).verify(sig, punch_payload(nonce, gateway_id, peer, cands, der))
    except InvalidSignature as e:
        raise ValueError("bad punch answer") from e
    if any(p not in offered for p in peer):
        raise ValueError("bad punch answer")
    parsed = parse_cands(cands, allow_loopback)
    cert = x509.load_der_x509_certificate(der)
    key = cert.public_key()
    if not isinstance(key, Ed25519PublicKey) or key.public_bytes(
            serialization.Encoding.Raw, serialization.PublicFormat.Raw) != pub:
        raise ValueError("bad punch answer")
    return parsed, der


# ---- STUN (RFC 8489 Binding, the subset stun.go speaks) -------------------------------------------------------------

def stun_request(txid):
    """A Binding request with the 12-byte transaction id ``txid``."""
    return struct.pack("!HHI", 0x0001, 0, _STUN_MAGIC) + txid


def stun_mapped(b, txid):
    """The (XOR-)MAPPED-ADDRESS ``(ip, port)`` of a Binding success for ``txid``, or None.

    Security: bounded parse (at most 1280 bytes, 16 attributes, no attribute past the end; CWE-125, CWE-834); only an
    answer to our own random transaction id counts (CWE-345)."""
    if not 20 <= len(b) <= 1280:
        return None
    mtype, n, cookie = struct.unpack("!HHI", b[:8])
    if mtype != 0x0101 or cookie != _STUN_MAGIC or n % 4 or 20 + n != len(b) or b[8:20] != txid:
        return None
    key = struct.pack("!I", _STUN_MAGIC) + txid
    body, xor, plain = b[20:], None, None
    for _ in range(16):
        if not body:
            break
        if len(body) < 4:
            return None
        t, ln = struct.unpack("!HH", body[:4])
        padded = (ln + 3) & ~3
        if 4 + padded > len(body):
            return None
        v = body[4:4 + ln]
        if t in (0x0020, 0x0001) and len(v) >= 4:
            fam, port = v[1], struct.unpack("!H", v[2:4])[0]
            raw = v[4:]
            if t == 0x0020:
                port ^= _STUN_MAGIC >> 16
                raw = bytes(x ^ y for x, y in zip(raw, key))
            ip = (ipaddress.IPv4Address(raw) if fam == 1 and len(raw) == 4 else
                  ipaddress.IPv6Address(raw) if fam == 2 and len(raw) == 16 else None)
            if ip is not None:
                if t == 0x0020 and xor is None:
                    xor = (_unmap(ip), port)
                elif t == 0x0001 and plain is None:
                    plain = (_unmap(ip), port)
        body = body[4 + padded:]
    else:
        if body:
            return None
    return xor or plain


# ---- the shared UDP socket ----------------------------------------------------------------------------------------

class _Shared(asyncio.DatagramProtocol):
    """One UDP socket: STUN answers go to their waiting request, QUIC datagrams to the connection dialled to that
    address, everything else (probes, strangers) is dropped."""

    def __init__(self):
        self.transport = None
        self.stun = {}  # txid -> future
        self.conns = {}  # (ip text, port) -> QuicConnectionProtocol

    def connection_made(self, transport):
        self.transport = transport

    def datagram_received(self, data, addr):
        key = (addr[0], addr[1])
        if len(data) >= 20 and data[4:8] == struct.pack("!I", _STUN_MAGIC):
            fut = self.stun.get(bytes(data[8:20]))
            if fut is not None and not fut.done():
                got = stun_mapped(bytes(data), bytes(data[8:20]))
                if got is not None:
                    fut.set_result(got)
            return
        proto = self.conns.get(key)
        if proto is not None and data and data[0] & 0x40:  # the QUIC fixed bit; a 1-byte probe is 0x00
            proto.datagram_received(data, addr)


class _SendOnly:
    """The transport a QUIC connection sees: sends go out on the shared socket."""

    def __init__(self, shared):
        self._shared = shared

    def sendto(self, data, addr):
        if self._shared.transport is not None:
            self._shared.transport.sendto(data, addr)

    def close(self):
        pass

    def get_extra_info(self, name, default=None):
        return default


class _Path(QuicConnectionProtocol if HAVE_AIOQUIC else object):
    """A QUIC connection to the gateway's agent (aioquic's protocol on the shared socket)."""


# ---- the dialer ----------------------------------------------------------------------------------------------------

class PunchDialer:
    """Direct QUIC paths to one gateway, punched through both NATs, with the relay as signaling and fallback.

    :param gateway_id: 40-hex gateway id. :param relays: ``(host, port[, tls name])`` relays (signaling and STUN).
    :param rendezvous: ``(host, port[, tls name])`` HTTPS rendezvous services (signaling after the relays).
    :param relay_ctx: TLS context for relays and rendezvous (reach.relay_context).
    :param stun: extra STUN servers as ``(host, port)``. :param allow_loopback: TEST ONLY, loopback candidates.
    """

    def __init__(self, gateway_id, relays, relay_ctx, rendezvous=(), stun=(), allow_loopback=False):
        if not HAVE_AIOQUIC:
            raise RuntimeError("aioquic is not installed")
        self.gateway_id, self.relays, self.ctx = gateway_id, list(relays), relay_ctx
        self.rendezvous, self.stun, self.allow_loopback = list(rendezvous), list(stun), allow_loopback
        self._loop = asyncio.new_event_loop()
        threading.Thread(target=self._loop.run_forever, name="reach-quic", daemon=True).start()
        self._shared = None
        self._path = None
        self._running = False
        self._last = -RETRY_AFTER_S
        self._lock = threading.Lock()

    # -- public, called from other threads --

    @property
    def path(self):
        """``"quic"`` while a direct path is up, else ``"relay"``."""
        return "quic" if self._path is not None else "relay"

    def maybe_punch(self):
        """Start one background punch unless a path is up, one runs, or one failed less than 2 minutes ago."""
        with self._lock:
            if self._path is not None or self._running or time.monotonic() - self._last < RETRY_AFTER_S:
                return
            self._running, self._last = True, time.monotonic()
        asyncio.run_coroutine_threadsafe(self._punch_logged(), self._loop)

    def punch_now(self, timeout=PUNCH_TIMEOUT_S + 1):
        """Punch and wait (rendezvous only, no relay to fall back on). True when a path is up."""
        if self._path is not None:
            return True
        with self._lock:
            self._running, self._last = True, time.monotonic()
        fut = asyncio.run_coroutine_threadsafe(self._punch_logged(), self._loop)
        try:
            fut.result(timeout)
        except (concurrent.futures.TimeoutError, OSError):
            pass
        return self._path is not None

    def splice(self, sock, port, idle=reach.IDLE_TIMEOUT_S):
        """Carry the local socket over a new QUIC stream to ``port``; block until it ends.

        :returns: ``(bytes up, bytes down)``, or None when no path is up or the stream could not be opened (then the
            caller uses the relay; the socket is untouched)."""
        if self._path is None:
            return None
        opened = concurrent.futures.Future()
        fut = asyncio.run_coroutine_threadsafe(self._splice(sock, port, idle, opened), self._loop)
        try:
            if not opened.result(STREAM_OPEN_S + 1):
                return None
        except concurrent.futures.TimeoutError:
            fut.cancel()
            return None
        return fut.result()

    def close(self):
        """Close the path and stop the loop."""
        def stop():
            if self._path is not None:
                self._path.close()
                self._path.transmit()
            if self._shared and self._shared.transport:
                self._shared.transport.close()
            self._loop.stop()
        self._loop.call_soon_threadsafe(stop)

    # -- the punch, on the loop --

    async def _punch_logged(self):
        start = time.monotonic()
        try:
            await asyncio.wait_for(self._punch(), PUNCH_TIMEOUT_S)
            log.info("reach dial kind=punch gateway=%s outcome=ok ms=%d", self.gateway_id,
                     int((time.monotonic() - start) * 1000))
        except (Exception, asyncio.TimeoutError) as e:  # any failure: stay on the relay path
            why = e.code if isinstance(e, reach.RelayRefused) else type(e).__name__
            log.info("reach dial kind=punch gateway=%s outcome=failed err=%s", self.gateway_id, why)
        finally:
            with self._lock:
                self._running = False

    async def _socket(self):
        if self._shared is None:
            bind = "127.0.0.1" if self.allow_loopback else "0.0.0.0"
            _, self._shared = await self._loop.create_datagram_endpoint(_Shared, local_addr=(bind, 0),
                                                                         family=socket.AF_INET)
        return self._shared

    async def _mapped(self, sh, servers):
        """This socket's public address from the first STUN server that answers (2 s), or None."""
        futs = []
        for host, port in servers:
            try:
                infos = await self._loop.getaddrinfo(host, port, family=socket.AF_INET, type=socket.SOCK_DGRAM)
            except OSError:
                continue
            if not infos:
                continue
            txid = secrets.token_bytes(12)  # SECURITY: CSPRNG transaction id (CWE-330)
            fut = self._loop.create_future()
            sh.stun[txid] = fut
            futs.append((txid, fut))
            sh.transport.sendto(stun_request(txid), infos[0][4][:2])
        try:
            if not futs:
                return None
            done, _ = await asyncio.wait([f for _, f in futs], timeout=STUN_WAIT_S,
                                         return_when=asyncio.FIRST_COMPLETED)
            return next(iter(done)).result() if done else None
        finally:
            for txid, f in futs:
                sh.stun.pop(txid, None)
                f.cancel()

    async def _candidates(self, sh):
        port = sh.transport.get_extra_info("sockname")[1]
        out = []
        m = await self._mapped(sh, [(r[0], r[1]) for r in self.relays] + self.stun)
        if m is not None and isinstance(m[0], ipaddress.IPv4Address) and cand_allowed(m[0], self.allow_loopback):
            out.append(m)
        # The address of the default route, for a gateway behind the same NAT (no datagram is sent by connect).
        try:
            with socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as s:
                s.connect(("192.0.2.1", 9))  # TEST-NET-1, never routed anywhere real
                ip = ipaddress.ip_address(s.getsockname()[0])
            if is_host_cand(ip) and not ip.is_loopback and cand_allowed(ip) and (ip, port) not in out:
                out.append((ip, port))
        except OSError:
            pass
        if self.allow_loopback:
            lo = (ipaddress.ip_address("127.0.0.1"), port)
            if lo not in out:
                out.append(lo)
        return out[:MAX_CANDS]

    def _signal_relay(self, relay, nonce, offered):
        """Blocking: the offer through one relay and its answer (run in a worker thread)."""
        s = reach.open_tls(relay, self.ctx, PUNCH_TIMEOUT_S)
        try:
            s.sendall(f"PUNCH {self.gateway_id}\n".encode())
            s.sendall(json.dumps({"t": "offer", "nonce": nonce, "cands": offered}, separators=(",", ":")).encode()
                      + b"\n")
            m = json.loads(reach.read_line(s, MAX_MSG))
        finally:
            s.close()
        if isinstance(m, dict) and m.get("t") == "error":
            code = m.get("code") if isinstance(m.get("code"), str) else ""
            raise reach.RelayRefused(code if reach.ERR_CODE.match(code) else "unknown")
        return m

    def _signal_rendezvous(self, rv, nonce, offered):
        """Blocking: POST /v1/reach/connect to one rendezvous service and return its answer."""
        host, port = rv[0], rv[1]
        name = rv[2] if len(rv) > 2 else host
        c = http.client.HTTPSConnection(host, port, timeout=PUNCH_TIMEOUT_S, context=self.ctx)
        try:
            if name != host:  # TEST ONLY: a loopback address with the certificate's name
                c.sock = self.ctx.wrap_socket(socket.create_connection((host, port), PUNCH_TIMEOUT_S),
                                              server_hostname=name)
            body = json.dumps({"v": 1, "gateway_id": self.gateway_id, "nonce": nonce, "cands": offered})
            c.request("POST", "/v1/reach/connect", body=body, headers={
                "Content-Type": "application/json", "User-Agent": "p2pnode/reach"})
            r = c.getresponse()
            data = r.read(MAX_RV_ANSWER + 1)  # SECURITY: bounded answer (CWE-400); redirects are not followed
            if r.status != 200 or len(data) > MAX_RV_ANSWER:
                raise OSError(f"rendezvous refused the connect ({r.status})")
            ans = json.loads(data).get("answer")
        finally:
            c.close()
        if not isinstance(ans, dict):
            raise OSError("bad rendezvous answer")
        ans["t"] = "answer"  # checkAnswer verifies every field; the type is the only one the rendezvous leaves out
        return ans

    async def _punch(self):
        sh = await self._socket()
        mine = await self._candidates(sh)
        if not mine:
            raise OSError("no UDP candidates (UDP blocked?)")
        nonce = secrets.token_hex(32)  # SECURITY: fresh per punch, signed by the gateway (CWE-294)
        offered = [cand_text(ip, p) for ip, p in mine]
        last = OSError("no relay or rendezvous")
        signals = [(self._signal_relay, r) for r in self.relays] + [(self._signal_rendezvous, r) for r in self.rendezvous]
        for fn, ep in signals:
            try:
                ans = await self._loop.run_in_executor(None, fn, ep, nonce, offered)
            except (OSError, ValueError, ssl.SSLError) as e:
                last = e
                continue
            cands, der = check_answer(ans, self.gateway_id, nonce, offered, self.allow_loopback)
            targets = [t for t in punch_targets(cands, mine, self.allow_loopback)
                       if isinstance(t[0], ipaddress.IPv4Address)]  # this socket is IPv4
            if not targets:
                raise OSError("no usable gateway candidate")
            probe = self._loop.create_task(self._probe(sh, targets))
            try:
                path = await self._dial_first(sh, targets, der)
            finally:
                probe.cancel()
            self._adopt(path)
            return
        raise last

    async def _probe(self, sh, targets):
        """1-byte datagrams so this side's NAT lets the gateway's packets in (bounded, CWE-406)."""
        for _ in range(PROBE_ROUNDS):
            for ip, p in targets:
                sh.transport.sendto(b"\x00", (str(ip), p))
            await asyncio.sleep(PROBE_EVERY_S)

    def _config(self, der):
        cfg = QuicConfiguration(is_client=True, alpn_protocols=[QUIC_ALPN], idle_timeout=IDLE_TIMEOUT_S,
                                server_name=reach.relay_name(self.gateway_id))
        # SECURITY: the signed certificate is the only trusted root; the relay name is the server name (CWE-295).
        cfg.load_verify_locations(cadata=ssl.DER_cert_to_PEM_cert(der).encode())
        return cfg

    async def _dial_first(self, sh, targets, der):
        """QUIC to every target at once; keep the first handshake that completes and presents the signed cert."""
        protos = []
        for ip, p in targets:
            from aioquic.quic.connection import QuicConnection
            proto = _Path(QuicConnection(configuration=self._config(der)))
            proto.connection_made(_SendOnly(sh))
            sh.conns[(str(ip), p)] = proto
            proto.connect((str(ip), p))
            protos.append(proto)
        won = None
        waits = {asyncio.ensure_future(pr.wait_connected()): pr for pr in protos}
        try:
            pending = set(waits)
            while pending and won is None:
                done, pending = await asyncio.wait(pending, return_when=asyncio.FIRST_COMPLETED)
                for d in done:
                    pr = waits[d]
                    if d.exception() is None and self._cert_is(pr, der):
                        won = pr
                        break
        finally:
            for f, pr in waits.items():
                f.cancel()
                if pr is not won:
                    w = getattr(pr, "_connected_waiter", None)
                    if w is not None:  # its handshake is abandoned: consume the error it ends with
                        w.add_done_callback(lambda fut: fut.cancelled() or fut.exception())
                    pr.close()
                    pr.transmit()
                    for k, v in list(sh.conns.items()):
                        if v is pr:
                            del sh.conns[k]
        if won is None:
            raise OSError("punch timed out")
        return won

    @staticmethod
    def _cert_is(proto, der):
        """SECURITY: the peer presented exactly the certificate the gateway signed (defence in depth, CWE-295)."""
        cert = getattr(getattr(proto._quic, "tls", None), "_peer_certificate", None)
        return cert is not None and cert.public_bytes(serialization.Encoding.DER) == der

    def _adopt(self, proto):
        self._path = proto

        async def watch():
            while True:
                try:
                    await asyncio.wait_for(proto.wait_closed(), KEEPALIVE_S)
                    break
                except asyncio.TimeoutError:
                    proto._quic.send_ping(0)  # keepalive: holds both NAT mappings open
                    proto.transmit()
            if self._path is proto:
                self._path = None
            log.info("reach dial kind=path gateway=%s path=relay reason=quic_closed", self.gateway_id)
        self._loop.create_task(watch())

    async def _splice(self, sock, port, idle, opened):
        proto = self._path
        try:
            if proto is None:
                raise OSError("no path")
            sr, sw = await asyncio.wait_for(proto.create_stream(), STREAM_OPEN_S)
            sw.write(struct.pack("!H", port))
            lr, lw = await asyncio.open_connection(sock=sock)
        except (OSError, asyncio.TimeoutError, ConnectionError):
            opened.set_result(False)
            return None
        opened.set_result(True)
        counts, last = [0, 0], [time.monotonic()]
        sid = sw.get_extra_info("stream_id")

        async def up():
            try:
                while True:
                    data = await lr.read(65536)
                    if not data:
                        break
                    sw.write(data)
                    counts[0] += len(data)
                    last[0] = time.monotonic()
                    # SECURITY: QUIC writes are buffered without limit in aioquic; wait while too much is queued
                    # so a fast local writer cannot grow memory without bound (CWE-400).
                    while _queued(proto, sid) > MAX_QUEUED and not proto._closed.is_set():
                        await asyncio.sleep(0.01)
            except (OSError, ConnectionError):
                pass
            finally:
                if sw.can_write_eof():
                    sw.write_eof()

        async def down():
            try:
                while True:
                    data = await sr.read(65536)
                    if not data:
                        break
                    lw.write(data)
                    await lw.drain()
                    counts[1] += len(data)
                    last[0] = time.monotonic()
            except (OSError, ConnectionError):
                pass
            finally:
                try:
                    lw.write_eof()
                except (OSError, RuntimeError):
                    pass

        tasks = [asyncio.ensure_future(up()), asyncio.ensure_future(down())]
        while not all(t.done() for t in tasks):
            await asyncio.wait(tasks, timeout=1.0)
            if time.monotonic() - last[0] > idle:
                break  # SECURITY: a stalled pair is freed (CWE-400)
        for t in tasks:
            t.cancel()
        lw.close()
        sw.close()
        return counts[0], counts[1]


def _queued(proto, sid):
    """Bytes aioquic still holds for stream ``sid`` (0 when unknown)."""
    st = getattr(proto._quic, "_streams", {}).get(sid)
    buf = getattr(getattr(st, "sender", None), "_buffer", b"")
    try:
        return len(buf)
    except TypeError:
        return 0


def available():
    """True when aioquic is installed (the punch is possible)."""
    return HAVE_AIOQUIC and os.environ.get("P2P_REACH_NO_QUIC") != "1"
