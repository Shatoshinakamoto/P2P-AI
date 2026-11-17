"""Tests for the Python node's direct QUIC path (p2pnode/reach_quic.py, ADR-026 phase 2b part 2).

What is checked (no network; the end-to-end proof is the Go interop test P2P-AI-Nodes/Go/internal/reach/pyinterop_test.go
and the two-NAT Docker scenarios python-cone / python-symmetric):
  1. Candidate rules (the same as punch.go): canonical text, never unspecified, multicast, link-local or loopback,
     at most 8, no duplicates; private candidates only behind the same NAT.
  2. The signed answer (R1): a good answer passes; a forged signature, another gateway's key, a certificate with
     another key, a candidate the node never offered, non-canonical base64, a bad candidate and a wrong type all fail.
  3. STUN: XOR-MAPPED-ADDRESS for IPv4 and IPv6, MAPPED-ADDRESS fallback, another transaction id, a truncated
     attribute and a wrong cookie are refused.
  4. Config: punch, rendezvous and stun allow-lists; rendezvous-only needs punch and a STUN server; without aioquic
     a relay setup stays on the relay and a rendezvous-only setup is refused.
  5. The certificate check after the handshake compares the exact DER.
Security: CWE-290, CWE-345, CWE-347, CWE-406, CWE-918, CWE-125, CWE-20. Keys are made fresh per test.
Run: python3 -m pytest -q tests/test_reach_quic.py (parts that need aioquic are skipped without it)
"""
import base64
import datetime
import hashlib
import ipaddress
import json
import pathlib
import ssl
import struct
import sys

sys.path.insert(0, str(pathlib.Path(__file__).parents[1]))
from p2pnode import config, reach, reach_quic as rq  # noqa: E402

import pytest  # noqa: E402
from cryptography import x509  # noqa: E402
from cryptography.hazmat.primitives import serialization  # noqa: E402
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey  # noqa: E402
from cryptography.x509.oid import NameOID  # noqa: E402

IP = ipaddress.ip_address


def gw_key():
    k = Ed25519PrivateKey.generate()
    pub = k.public_key().public_bytes(serialization.Encoding.Raw, serialization.PublicFormat.Raw)
    return k, pub, hashlib.sha256(pub).hexdigest()[:40]


def self_cert(key, gid):
    """A certificate like the Go agent's selfCert: self-signed with the gateway key, for the relay name."""
    name = x509.Name([x509.NameAttribute(NameOID.COMMON_NAME, reach.relay_name(gid))])
    now = datetime.datetime.now(datetime.timezone.utc)
    c = (x509.CertificateBuilder().subject_name(name).issuer_name(name).public_key(key.public_key())
         .serial_number(x509.random_serial_number()).not_valid_before(now - datetime.timedelta(hours=1))
         .not_valid_after(now + datetime.timedelta(days=30))
         .add_extension(x509.SubjectAlternativeName([x509.DNSName(reach.relay_name(gid))]), critical=False)
         .add_extension(x509.BasicConstraints(ca=True, path_length=0), critical=True)
         .sign(key, None))
    return c.public_bytes(serialization.Encoding.DER)


def answer(key, pub, gid, nonce, peer, cands, der=None, sig_key=None):
    der = der or self_cert(key, gid)
    sig = (sig_key or key).sign(rq.punch_payload(nonce, gid, peer, cands, der))
    return {"t": "answer", "peer": peer, "cands": cands, "cert": base64.b64encode(der).decode(),
            "public_key": base64.b64encode(pub).decode(), "sig": base64.b64encode(sig).decode()}


# --- 1. candidates ---------------------------------------------------------------------------------------------------

def test_candidate_rules():
    assert rq.parse_cands(["203.0.113.5:4000", "10.0.0.2:4000"]) == [(IP("203.0.113.5"), 4000), (IP("10.0.0.2"), 4000)]
    assert rq.parse_cands(["[2001:db8::1]:443"]) == [(IP("2001:db8::1"), 443)]
    for bad in (["203.0.113.5:0"], ["0.0.0.0:1"], ["224.0.0.1:1"], ["169.254.169.254:80"], ["127.0.0.1:1"],
                ["[::1]:1"], ["[fe80::1]:1"], ["203.0.113.5:01"], ["203.0.113.005:1"], ["[2001:DB8::1]:1"],
                ["2001:db8::1:1"], ["203.0.113.5:4000", "203.0.113.5:4000"], [f"203.0.113.{i}:1" for i in range(9)],
                [], "x", [5]):
        with pytest.raises(ValueError):
            rq.parse_cands(bad)
    assert rq.parse_cands(["127.0.0.1:1"], allow_loopback=True)  # TEST ONLY switch


def test_private_candidates_only_behind_the_same_nat():
    peer = [(IP("198.51.100.7"), 5000), (IP("192.168.1.4"), 5000)]
    other_nat = [(IP("203.0.113.9"), 6000), (IP("192.168.1.9"), 6000)]
    same_nat = [(IP("198.51.100.7"), 6000), (IP("192.168.1.9"), 6000)]
    # SECURITY: a peer cannot make this node spray datagrams at someone's LAN (R4, CWE-406).
    assert rq.punch_targets(peer, other_nat) == [(IP("198.51.100.7"), 5000)]
    assert rq.punch_targets(peer, same_nat) == peer
    assert rq.is_host_cand(IP("100.64.1.1")) and rq.is_host_cand(IP("fd00::1")) and not rq.is_host_cand(IP("8.8.8.8"))


# --- 2. the signed answer --------------------------------------------------------------------------------------------

NONCE = "ab" * 32
OFFER = ["198.51.100.7:5000", "192.168.1.4:5000"]
CANDS = ["203.0.113.9:6000"]


def test_good_answer_passes():
    k, pub, gid = gw_key()
    der = self_cert(k, gid)
    cands, got_der = rq.check_answer(answer(k, pub, gid, NONCE, OFFER[:1], CANDS, der), gid, NONCE, OFFER)
    assert cands == [(IP("203.0.113.9"), 6000)] and got_der == der


def test_forged_answers_fail():
    k, pub, gid = gw_key()
    k2, pub2, gid2 = gw_key()
    good = answer(k, pub, gid, NONCE, OFFER, CANDS)
    cases = {
        "another nonce": answer(k, pub, gid, "cd" * 32, OFFER, CANDS),
        "signed by another key": answer(k, pub, gid, NONCE, OFFER, CANDS, sig_key=k2),
        "another gateway's key": answer(k2, pub2, gid2, NONCE, OFFER, CANDS),
        "certificate with another key": answer(k, pub, gid, NONCE, OFFER, CANDS, der=self_cert(k2, gid)),
        "candidate never offered": answer(k, pub, gid, NONCE, OFFER + ["198.51.100.8:1"], CANDS),
        "bad gateway candidate": answer(k, pub, gid, NONCE, OFFER, ["169.254.169.254:80"]),
        "wrong type": dict(good, t="punch"),
        "candidates changed after signing": dict(good, cands=["203.0.113.10:6000"]),
        "non-canonical base64": dict(good, public_key=good["public_key"].rstrip("=") + "=="),
        "short key": dict(good, public_key=base64.b64encode(pub[:31]).decode()),
        "cands not a list": dict(good, cands="203.0.113.9:6000"),
    }
    for why, m in cases.items():
        with pytest.raises(ValueError):
            rq.check_answer(m, gid, NONCE, OFFER)
            pytest.fail(why)


def test_payload_matches_the_go_format():
    """The exact bytes punch.go signs (punchPayload)."""
    der = b"\x01\x02"
    want = ("P2PREACH-PUNCH-V1\n" + NONCE + "\n" + "a" * 40 + "\n" + "1.2.3.4:5,[2001:db8::1]:6\n" + "7.8.9.10:11\n"
            + hashlib.sha256(der).hexdigest()).encode()
    assert rq.punch_payload(NONCE, "a" * 40, ["1.2.3.4:5", "[2001:db8::1]:6"], ["7.8.9.10:11"], der) == want


# --- 3. STUN ---------------------------------------------------------------------------------------------------------

def stun_success(txid, attrs):
    body = b"".join(struct.pack("!HH", t, len(v)) + v + b"\x00" * ((4 - len(v) % 4) % 4) for t, v in attrs)
    return struct.pack("!HHI", 0x0101, len(body), 0x2112A442) + txid + body


def xor_v4(ip, port, txid):
    key = struct.pack("!I", 0x2112A442)
    raw = bytes(a ^ b for a, b in zip(IP(ip).packed, key))
    return struct.pack("!BBH", 0, 1, port ^ 0x2112) + raw


def test_stun():
    txid = bytes(range(12))
    assert rq.stun_request(txid) == struct.pack("!HHI", 1, 0, 0x2112A442) + txid
    msg = stun_success(txid, [(0x8022, b"soft"), (0x0020, xor_v4("203.0.113.5", 40000, txid))])
    assert rq.stun_mapped(msg, txid) == (IP("203.0.113.5"), 40000)
    key = struct.pack("!I", 0x2112A442) + txid
    v6 = struct.pack("!BBH", 0, 2, 443 ^ 0x2112) + bytes(a ^ b for a, b in zip(IP("2001:db8::7").packed, key))
    assert rq.stun_mapped(stun_success(txid, [(0x0020, v6)]), txid) == (IP("2001:db8::7"), 443)
    plain = struct.pack("!BBH", 0, 1, 9) + IP("198.51.100.1").packed
    assert rq.stun_mapped(stun_success(txid, [(0x0001, plain)]), txid) == (IP("198.51.100.1"), 9)
    # SECURITY: refused: another transaction (CWE-345), an attribute past the end (CWE-125), a wrong cookie.
    assert rq.stun_mapped(msg, bytes(12)) is None
    assert rq.stun_mapped(msg[:-4] + b"", txid) is None
    bad = bytearray(msg)
    bad[4] ^= 0xFF
    assert rq.stun_mapped(bytes(bad), txid) is None
    assert rq.stun_mapped(b"\x00" * 10, txid) is None


# --- 4. config -------------------------------------------------------------------------------------------------------

GID = "a" * 40
BASE = {"node_name": "n", "gateway_url": f"https://{GID}{reach.REACH_SUFFIX}:8090", "gateway_id": "g",
        "gateway_public_key_hex": "a" * 64}


def test_config_punch_rules():
    ok = config.parse(json.dumps(dict(BASE, reach={"relays": ["https://r.example.org/"],
                                                   "rendezvous": ["https://rv.example.org/"], "stun": ["stun.example.org:3478"]})))
    assert ok["reach"]["punch"] is True and ok["reach"]["rendezvous"] == ["https://rv.example.org/"]
    rv_only = config.parse(json.dumps(dict(BASE, reach={"rendezvous": ["https://rv.example.org/"],
                                                        "stun": ["stun.example.org:3478"]})))
    assert rv_only["reach"]["relays"] == []
    for bad, why in [
        (dict(BASE, reach={"relays": ["https://r.example.org/"], "punch": "yes"}), "true or false"),
        (dict(BASE, reach={"rendezvous": ["https://rv.example.org/"]}), "at least one reach.stun"),
        (dict(BASE, reach={"rendezvous": ["https://rv.example.org/"], "stun": ["s.example.org:3478"], "punch": False}),
         "reach.punch"),
        (dict(BASE, reach={"stun": ["s.example.org:3478"]}), "needs reach.relays"),
        (dict(BASE, reach={"relays": ["https://r.example.org/"], "stun": ["169.254.169.254:3478"]}), "not allowed"),
        (dict(BASE, reach={"relays": ["https://r.example.org/"], "stun": ["udp://x:1"]}), "host:port"),
        (dict(BASE, reach={"relays": ["https://r.example.org/"], "rendezvous": ["http://rv.example.org/"]}), "bad relay URL"),
        (dict(BASE, gateway_dial="127.0.0.1:1", reach={"rendezvous": ["https://rv.example.org/"], "stun": ["s.example.org:1"]}),
         "not both"),
    ]:
        with pytest.raises(config.ConfigError, match=why):
            config.parse(json.dumps(bad))


def test_without_aioquic(monkeypatch):
    monkeypatch.setenv("P2P_REACH_NO_QUIC", "1")
    block = reach.validate({"relays": ["https://r.example.org/"]}, BASE["gateway_url"])
    fwd = reach.RelayForwarder.from_config(BASE["gateway_url"], block)
    assert fwd.punch is None  # fail safe: the relay path, never something weaker
    block = reach.validate({"rendezvous": ["https://rv.example.org/"], "stun": ["s.example.org:1"]}, BASE["gateway_url"])
    with pytest.raises(reach.ReachError, match="aioquic"):
        reach.RelayForwarder.from_config(BASE["gateway_url"], block)


# --- 5. the certificate after the handshake ----------------------------------------------------------------------------

def test_peer_certificate_must_be_the_signed_one():
    k, _, gid = gw_key()
    der = self_cert(k, gid)
    other = self_cert(gw_key()[0], gid)

    class P:  # a stand-in for the aioquic protocol
        class _quic:
            class tls:
                _peer_certificate = x509.load_der_x509_certificate(der)

    assert rq.PunchDialer._cert_is(P, der)
    assert not rq.PunchDialer._cert_is(P, other)

    class Q:
        class _quic:
            tls = None

    assert not rq.PunchDialer._cert_is(Q, der)


@pytest.mark.skipif(not rq.HAVE_AIOQUIC, reason="aioquic not installed")
def test_quic_config_trusts_only_the_signed_certificate():
    k, _, gid = gw_key()
    der = self_cert(k, gid)
    d = rq.PunchDialer(gid, [("127.0.0.1", 1)], reach.relay_context())
    try:
        cfg = d._config(der)
        assert cfg.server_name == reach.relay_name(gid) and cfg.alpn_protocols == ["p2preach/1"]
        assert cfg.cadata and cfg.cafile is None and cfg.capath is None
        # aioquic verifies when verify_mode is None (its default) or CERT_REQUIRED: never off (CWE-295).
        assert cfg.verify_mode in (None, ssl.CERT_REQUIRED)
    finally:
        d.close()
