"""Generates spec/vectors.json (cross-language conformance vectors). Run: python gen_vectors.py
Signatures use the `cryptography` package (Ed25519 is deterministic, so vectors are reproducible)."""
import base64, gzip, hashlib, json, struct, pathlib
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey
from cryptography.hazmat.primitives import serialization

def keypair(seed):
    k = Ed25519PrivateKey.from_private_bytes(seed)
    pub = k.public_key().public_bytes(serialization.Encoding.Raw, serialization.PublicFormat.Raw)
    return k, pub

node_seed = bytes(range(32))
gw_seed = bytes(range(100, 132))
nk, npub = keypair(node_seed)
gk, gpub = keypair(gw_seed)
v = {}
v["peer_id"] = {"seed_hex": node_seed.hex(), "public_key_hex": npub.hex(),
                "peer_id": hashlib.sha256(npub).hexdigest()[:40]}

cn, sn, gid = bytes([1]) * 32, bytes([2]) * 32, "gw-1"
signed = b"P2PNODE-AUTH-V1" + cn + sn + gid.encode()
v["auth"] = {"client_nonce_hex": cn.hex(), "server_nonce_hex": sn.hex(), "gateway_id": gid,
             "signed_bytes_hex": signed.hex(), "signature_hex": nk.sign(signed).hex()}

def env_bytes(gid, iss, exp, nonce, payload):
    g = gid.encode()
    return b"P2PNODE-CMD-V1" + struct.pack(">H", len(g)) + g + struct.pack(">qq", iss, exp) + \
        struct.pack(">H", len(nonce)) + nonce + payload

payload = json.dumps({"command_id": "c1", "type": "health_check", "health_check": {}}, separators=(",", ":")).encode()
nonce = bytes([7]) * 16
sb = env_bytes("gw-1", 1000, 1100, nonce, payload)
v["envelope"] = {"gateway_seed_hex": gw_seed.hex(), "gateway_public_key_hex": gpub.hex(), "gateway_id": "gw-1",
                 "issued_at_unix": 1000, "expires_at_unix": 1100, "nonce_hex": nonce.hex(),
                 "payload_b64": base64.b64encode(payload).decode(), "signed_bytes_hex": sb.hex(),
                 "signature_hex": gk.sign(sb).hex()}

D = ["a" * 64, "b" * 64, "c" * 64]
base = {"enabled": True, "mode": "PUBLIC", "trusted_gateways": ["gw-1"], "allowed_digests": D,
        "max_loaded_models": 2, "max_context_tokens": 8192, "max_gpu_util_pct": 90, "max_cpu_util_pct": 90, "max_temp_c": 80}
st0 = {"loaded": [], "gpu_util_pct": 10, "cpu_util_pct": 10, "temp_c": 50}
def case(name, expect, policy=None, state=None, **req):
    r = {"gateway_id": "gw-1", "op": "HEALTH_CHECK", "model_digest": "", "context_tokens": 0, "origin": "public"}
    r.update(req)
    return {"name": name, "policy": {**base, **(policy or {})}, "state": {**st0, **(state or {})}, "request": r, "expect": expect}
L = {"loaded": [D[0]]}
v["policy"] = [
    case("health ok", "ok"),
    case("disabled flag", "disabled", {"enabled": False}),
    case("mode disabled", "disabled", {"mode": "DISABLED"}),
    case("untrusted gateway", "untrusted_gateway", gateway_id="evil"),
    case("unknown op", "unknown_op", op="EXEC_SHELL"),
    case("empty op", "unknown_op", op=""),
    case("cancel ok", "ok", op="CANCEL_JOB"),
    case("load ok", "ok", op="LOAD_MODEL", model_digest=D[0]),
    case("load bad digest short", "bad_digest", op="LOAD_MODEL", model_digest="abc"),
    case("load bad digest upper", "bad_digest", op="LOAD_MODEL", model_digest="A" * 64),
    case("load not allowed", "model_not_allowed", op="LOAD_MODEL", model_digest="d" * 64),
    case("load cap reached", "too_many_models", None, {"loaded": [D[0], D[1]]}, op="LOAD_MODEL", model_digest=D[2]),
    case("load already loaded at cap ok", "ok", None, {"loaded": [D[0], D[1]]}, op="LOAD_MODEL", model_digest=D[0]),
    case("hard cap 2 despite policy 5", "too_many_models", {"max_loaded_models": 5}, {"loaded": [D[0], D[1]]}, op="LOAD_MODEL", model_digest=D[2]),
    case("policy max 1", "too_many_models", {"max_loaded_models": 1}, L, op="LOAD_MODEL", model_digest=D[1]),
    case("policy max 0", "too_many_models", {"max_loaded_models": 0}, op="LOAD_MODEL", model_digest=D[0]),
    case("unload loaded ok", "ok", None, L, op="UNLOAD_MODEL", model_digest=D[0]),
    case("unload not loaded", "not_loaded", op="UNLOAD_MODEL", model_digest=D[0]),
    case("infer ok", "ok", None, L, op="RUN_INFERENCE", model_digest=D[0], context_tokens=4096),
    case("infer not loaded", "not_loaded", op="RUN_INFERENCE", model_digest=D[0]),
    case("infer ctx too large", "context_too_large", None, L, op="RUN_INFERENCE", model_digest=D[0], context_tokens=9000),
    case("infer ctx negative", "context_too_large", None, L, op="RUN_INFERENCE", model_digest=D[0], context_tokens=-1),
    case("infer gpu overloaded", "overloaded", None, {**L, "gpu_util_pct": 95}, op="RUN_INFERENCE", model_digest=D[0]),
    case("infer cpu overloaded", "overloaded", None, {**L, "cpu_util_pct": 95}, op="RUN_INFERENCE", model_digest=D[0]),
    case("infer hot", "overloaded", None, {**L, "temp_c": 81}, op="RUN_INFERENCE", model_digest=D[0]),
    case("private denies public", "origin_denied", {"mode": "PRIVATE"}, L, op="RUN_INFERENCE", model_digest=D[0]),
    case("private allows owner", "ok", {"mode": "PRIVATE"}, L, op="RUN_INFERENCE", model_digest=D[0], origin="owner"),
    case("trusted allows trusted", "ok", {"mode": "TRUSTED"}, L, op="RUN_INFERENCE", model_digest=D[0], origin="trusted"),
    case("trusted denies admin", "origin_denied", {"mode": "TRUSTED"}, L, op="RUN_INFERENCE", model_digest=D[0], origin="admin"),
    case("admin_only allows admin", "ok", {"mode": "ADMIN_ONLY"}, L, op="RUN_INFERENCE", model_digest=D[0], origin="admin"),
    case("admin_only denies owner", "origin_denied", {"mode": "ADMIN_ONLY"}, L, op="RUN_INFERENCE", model_digest=D[0], origin="owner"),
]

cat = [("llama3.2:1b", 1.2, 1.3), ("llama3.2:3b", 3.2, 2.0), ("qwen2.5:7b", 7.6, 4.7), ("llama3.1:8b", 8.0, 4.9),
       ("qwen2.5:14b", 14.8, 9.0), ("qwen2.5:32b", 32.8, 20.0), ("llama3.1:70b", 70.6, 40.0)]
v["default_catalog"] = [{"name": n, "params_b": p, "size_gb": s} for n, p, s in cat]
def sel(name, hw, mx, expect):
    return {"name": name, "hardware": hw, "max_models": mx, "expect": expect}
gpu = lambda g: {"cpu_cores": 8, "ram_gb": 32, "gpus": [{"vendor": "x", "model": "y", "vram_gb": g}]}
cpu = lambda r: {"cpu_cores": 8, "ram_gb": r, "gpus": []}
v["select"] = [
    sel("24GB gpu", gpu(24), 2, ["qwen2.5:32b", "llama3.2:1b"]),
    sel("8GB gpu", gpu(8), 2, ["llama3.1:8b", "llama3.2:3b"]),
    sel("80GB gpu", gpu(80), 2, ["llama3.1:70b", "llama3.2:3b"]),
    sel("16GB cpu", cpu(16), 2, ["llama3.1:8b", "llama3.2:3b"]),
    sel("4GB cpu", cpu(4), 2, ["llama3.2:3b"]),
    sel("2GB cpu", cpu(2), 2, []),
    sel("1GB gpu", gpu(1), 2, []),
    sel("cap 1", gpu(24), 1, ["qwen2.5:32b"]),
    sel("cap above 2 clamps", gpu(24), 5, ["qwen2.5:32b", "llama3.2:1b"]),
    sel("cap 0", gpu(24), 0, []),
    sel("multi gpu uses single max", {"cpu_cores": 8, "ram_gb": 64, "gpus": [{"vendor": "x", "model": "y", "vram_gb": 8}, {"vendor": "x", "model": "y", "vram_gb": 8}]}, 2, ["llama3.1:8b", "llama3.2:3b"]),
]

text = ("hello distributed world " * 200).encode()
v["compression"] = {"plain_utf8": text.decode(), "gzip_b64": base64.b64encode(gzip.compress(text, mtime=0)).decode(),
                    "plain_sha256": hashlib.sha256(text).hexdigest(),
                    "bomb_gzip_b64": base64.b64encode(gzip.compress(b"\0" * 5_000_000, mtime=0)).decode(),
                    "bomb_limit": 1_000_000}

# platform_file (NODE-SPEC section 10): file contents every node must accept or refuse at start-up.
# Only the shape is checked on the node (a JSON object with capabilities_version 1, at most 16384
# bytes); the gateway validates every field.
_rec = {"capabilities_version": 1, "os": {"family": "linux", "distro": "debian", "version": "12", "arch": "amd64"},
        "toolchains": [{"language": "python", "version": "3.13.1", "tools": ["pip"]}]}
v["platform_file"] = [
    {"name": "valid record", "content": json.dumps(_rec), "ok": True},
    {"name": "minimal record", "content": '{"capabilities_version": 1}', "ok": True},
    {"name": "version 2", "content": '{"capabilities_version": 2}', "ok": False},
    {"name": "version as string", "content": '{"capabilities_version": "1"}', "ok": False},
    {"name": "no version", "content": '{"os": {}}', "ok": False},
    {"name": "array", "content": '[1, 2]', "ok": False},
    {"name": "not json", "content": 'capabilities_version=1', "ok": False},
    {"name": "oversized", "content": '{"capabilities_version": 1, "pad": "' + "x" * 16384 + '"}', "ok": False},
]

out = pathlib.Path(__file__).with_name("vectors.json")
out.write_text(json.dumps(v, indent=1) + "\n")
print("wrote", out, len(v["policy"]), "policy cases")
