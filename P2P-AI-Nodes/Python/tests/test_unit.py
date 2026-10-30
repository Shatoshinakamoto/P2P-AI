"""Unit tests driven by the shared cross-language vectors (spec/vectors.json)."""
import base64
import json
import pathlib
import sys

import pytest

sys.path.insert(0, str(pathlib.Path(__file__).parent))
from p2pnode import compression, config, crypto, models, policy, hardware  # noqa: E402
from p2pnode.executor import RateLimiter, prepare_prompt  # noqa: E402

V = json.loads((pathlib.Path(__file__).parents[2] / "spec" / "vectors.json").read_text())


def test_peer_id():
    i = crypto.Identity(bytes.fromhex(V["peer_id"]["seed_hex"]))
    assert i.public_key.hex() == V["peer_id"]["public_key_hex"]
    assert i.peer_id == V["peer_id"]["peer_id"]


def test_auth_signature():
    a = V["auth"]
    i = crypto.Identity(bytes.fromhex(V["peer_id"]["seed_hex"]))
    sb = crypto.auth_bytes(bytes.fromhex(a["client_nonce_hex"]), bytes.fromhex(a["server_nonce_hex"]), a["gateway_id"])
    assert sb.hex() == a["signed_bytes_hex"]
    assert i.sign(sb).hex() == a["signature_hex"]


def _env():
    e = V["envelope"]
    return e, {"payload_b64": e["payload_b64"], "signature_hex": e["signature_hex"], "gateway_id": e["gateway_id"],
               "issued_at_unix": e["issued_at_unix"], "expires_at_unix": e["expires_at_unix"], "nonce_hex": e["nonce_hex"]}


def test_envelope_vector_and_failures():
    e, env = _env()
    pub = bytes.fromhex(e["gateway_public_key_hex"])
    assert crypto.envelope_bytes(e["gateway_id"], 1000, 1100, bytes.fromhex(e["nonce_hex"]),
                                 base64.b64decode(e["payload_b64"])).hex() == e["signed_bytes_hex"]
    v = crypto.EnvelopeVerifier("gw-1", pub)
    assert v.verify(env, now=1010)["type"] == "health_check"
    with pytest.raises(crypto.EnvelopeError) as x:
        v.verify(env, now=1010)
    assert x.value.code == "replay"

    def code(mod, now=1010, gid="gw-1"):
        vv = crypto.EnvelopeVerifier(gid, pub)
        with pytest.raises(crypto.EnvelopeError) as ex:
            vv.verify({**env, **mod}, now=now)
        return ex.value.code
    assert code({}, gid="other") == "untrusted_gateway"
    assert code({}, now=1100) == "expired"
    assert code({}, now=900) == "from_future"
    assert code({"expires_at_unix": 1500}) == "ttl_too_long"
    assert code({"signature_hex": "00" * 64}) == "bad_signature"
    assert code({"gateway_id": "gw-1", "payload_b64": base64.b64encode(b"{}").decode()}) == "bad_signature"
    assert code({"nonce_hex": "zz"}) == "invalid_argument"


@pytest.mark.parametrize("c", V["policy"], ids=lambda c: c["name"])
def test_policy_vectors(c):
    assert policy.authorize(c["policy"], c["request"], c["state"]) == c["expect"]


def test_default_catalog_matches_vectors():
    assert models.DEFAULT_CATALOG == V["default_catalog"]


@pytest.mark.parametrize("c", V["select"], ids=lambda c: c["name"])
def test_select_vectors(c):
    assert models.select_models(c["hardware"], None, c["max_models"]) == c["expect"]


def test_compression_vectors():
    c = V["compression"]
    out = compression.decompress_b64(c["gzip_b64"], 1 << 20)
    assert out.decode() == c["plain_utf8"] and compression.sha256_hex(out) == c["plain_sha256"]
    assert compression.decompress_b64(compression.compress_b64(b"abc"), 10) == b"abc"
    with pytest.raises(compression.CompressionError):
        compression.decompress_b64(c["bomb_gzip_b64"], c["bomb_limit"])
    with pytest.raises(compression.CompressionError):
        compression.decompress_b64("!!!", 10)
    with pytest.raises(compression.CompressionError):
        compression.decompress_b64(base64.b64encode(b"notgzip").decode(), 10)


def test_prepare_prompt_files_and_limits():
    cfg = {"max_decompressed_bytes": 1000, "max_prompt_bytes": 500}
    f = {"name": "a.txt", "gzip_b64": compression.compress_b64(b"filedata"), "sha256": compression.sha256_hex(b"filedata")}
    out = prepare_prompt({"prompt": "hi", "files": [f]}, cfg)
    assert "filedata" in out and out.startswith("hi")
    with pytest.raises(compression.CompressionError):
        prepare_prompt({"prompt": "hi", "files": [dict(f, sha256="0" * 64)]}, cfg)
    with pytest.raises(compression.CompressionError):
        prepare_prompt({"prompt": "x" * 600}, cfg)
    with pytest.raises(compression.CompressionError):
        prepare_prompt({"prompt": "  "}, cfg)


def test_rate_limiter():
    t = [0.0]
    r = RateLimiter(2, clock=lambda: t[0])
    assert r.allow() and r.allow() and not r.allow()
    t[0] = 30.0
    assert r.allow()


def test_config_validation(tmp_path):
    good = {"node_name": "n", "gateway_url": "http://x", "gateway_id": "g", "gateway_public_key_hex": "a" * 64}
    c = config.parse(json.dumps(good))
    assert c["max_loaded_models"] == 2 and c["tls"]["pin_sha256"] == ""
    for bad in ({}, {**good, "mode": "X"}, {**good, "gateway_url": "ftp://x"}, {**good, "gateway_public_key_hex": "zz"},
                {**good, "rate_limit_per_min": 0}):
        with pytest.raises(config.ConfigError):
            config.parse(json.dumps(bad))
    with pytest.raises(config.ConfigError):
        config.parse("not json")


def test_nvidia_smi_parse():
    g = hardware.parse_nvidia_smi("NVIDIA RTX 4090, 24564, 20000, 12, 45\ngarbage\n")
    assert len(g) == 1 and round(g[0]["vram_gb"]) == 24 and g[0]["temp_c"] == 45
