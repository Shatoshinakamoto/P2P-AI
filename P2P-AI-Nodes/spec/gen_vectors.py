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
        "max_loaded_models": 2, "max_context_tokens": 8192, "max_gpu_util_pct": 90, "max_cpu_util_pct": 90, "max_temp_c": 80,
        "max_ram_util_pct": 90}
GiB = 1 << 30
st0 = {"loaded": [], "gpu_util_pct": 10, "cpu_util_pct": 10, "temp_c": 50, "ram_util_pct": 10, "mem_free_bytes": 64 * GiB}
def case(name, expect, policy=None, state=None, **req):
    r = {"gateway_id": "gw-1", "op": "HEALTH_CHECK", "model_digest": "", "context_tokens": 0, "origin": "public",
         "model_size_bytes": 0}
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
    # Resource admission: refuse gateway overcommit (NODE-SPEC section 4; CWE-770, CWE-400).
    case("load cpu overloaded", "overloaded", None, {"cpu_util_pct": 95}, op="LOAD_MODEL", model_digest=D[0]),
    case("load gpu overloaded", "overloaded", None, {"gpu_util_pct": 95}, op="LOAD_MODEL", model_digest=D[0]),
    case("load hot", "overloaded", None, {"temp_c": 81}, op="LOAD_MODEL", model_digest=D[0]),
    case("load ram overloaded", "overloaded", None, {"ram_util_pct": 95}, op="LOAD_MODEL", model_digest=D[0]),
    case("load ram at limit ok", "ok", None, {"ram_util_pct": 90}, op="LOAD_MODEL", model_digest=D[0]),
    case("load already loaded skips overload", "ok", None, {**L, "cpu_util_pct": 95}, op="LOAD_MODEL", model_digest=D[0]),
    case("load cap before overload", "too_many_models", None, {"loaded": [D[0], D[1]], "cpu_util_pct": 95}, op="LOAD_MODEL", model_digest=D[2]),
    case("load not allowed before overload", "model_not_allowed", None, {"cpu_util_pct": 95}, op="LOAD_MODEL", model_digest="d" * 64),
    case("load insufficient memory", "insufficient_memory", None, {"mem_free_bytes": 4 * GiB}, op="LOAD_MODEL", model_digest=D[0], model_size_bytes=8 * GiB),
    case("load exact fit ok", "ok", None, {"mem_free_bytes": 4 * GiB}, op="LOAD_MODEL", model_digest=D[0], model_size_bytes=4 * GiB),
    case("load one byte over", "insufficient_memory", None, {"mem_free_bytes": 4 * GiB}, op="LOAD_MODEL", model_digest=D[0], model_size_bytes=4 * GiB + 1),
    case("load no free memory", "insufficient_memory", None, {"mem_free_bytes": 0}, op="LOAD_MODEL", model_digest=D[0], model_size_bytes=1),
    case("load memory unknown ok", "ok", None, {"mem_free_bytes": -1}, op="LOAD_MODEL", model_digest=D[0], model_size_bytes=8 * GiB),
    case("load size unknown ok", "ok", None, {"mem_free_bytes": 0}, op="LOAD_MODEL", model_digest=D[0], model_size_bytes=0),
    case("load overload before memory", "overloaded", None, {"cpu_util_pct": 95, "mem_free_bytes": 4 * GiB}, op="LOAD_MODEL", model_digest=D[0], model_size_bytes=8 * GiB),
    case("load already loaded skips memory", "ok", None, {**L, "mem_free_bytes": 1}, op="LOAD_MODEL", model_digest=D[0], model_size_bytes=8 * GiB),
    case("infer ram overloaded", "overloaded", None, {**L, "ram_util_pct": 91}, op="RUN_INFERENCE", model_digest=D[0]),
    case("infer ram at limit ok", "ok", None, {**L, "ram_util_pct": 90}, op="RUN_INFERENCE", model_digest=D[0]),
    case("infer ignores memory", "ok", None, {**L, "mem_free_bytes": 0}, op="RUN_INFERENCE", model_digest=D[0], model_size_bytes=8 * GiB),
    case("ram limit 100 never overloads", "ok", {"max_ram_util_pct": 100}, {**L, "ram_util_pct": 100}, op="RUN_INFERENCE", model_digest=D[0]),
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

# ollama_url policy (NODE-SPEC section 10.1; SSRF defence, CWE-918). Config-time check of the URL text, and the
# connect-time check every resolved address must pass. Expect "ok"/"reject" for URLs, "allow"/"deny" for addresses.
def ou(url, expect, allow_remote=False):
    return {"url": url, "allow_remote": allow_remote, "expect": expect}
def oa(ip, expect, scheme="http", allow_remote=False):
    return {"ip": ip, "scheme": scheme, "allow_remote": allow_remote, "expect": expect}
v["ollama_url"] = {
    "urls": [
        ou("http://127.0.0.1:11434", "ok"), ou("http://localhost:11434", "ok"), ou("http://ollama:11434", "ok"),
        ou("http://Ollama:11434/", "ok"), ou("http://p2p_ollama:11434", "ok"), ou("http://host.docker.internal:11434", "ok"),
        ou("http://[::1]:11434", "ok"), ou("http://10.0.0.5:11434", "ok"), ou("http://172.18.0.3:11434", "ok"),
        ou("http://192.168.1.20", "ok"), ou("http://[fd12:3456::1]:11434", "ok"), ou("https://ollama.example:11434", "ok"),
        ou("https://203.0.113.10:11434", "ok", True), ou("https://[2001:db8::10]:11434", "ok", True),
        ou("", "reject"), ou("ftp://127.0.0.1:11434", "reject"), ou("file:///etc/passwd", "reject"),
        ou("HTTP://127.0.0.1:11434", "reject"), ou("http://", "reject"), ou("http:///api", "reject"),
        ou("http://169.254.169.254", "reject"), ou("https://169.254.169.254", "reject", True),
        ou("http://[fe80::1]:11434", "reject"), ou("http://[fd00:ec2::254]", "reject", True),
        ou("http://[::ffff:169.254.169.254]:11434", "reject"), ou("http://[::ffff:a9fe:a9fe]", "reject"),
        ou("https://[64:ff9b::a9fe:a9fe]", "reject", True), ou("http://0.0.0.0:11434", "reject"), ou("http://[::]:11434", "reject"),
        ou("http://224.0.0.1", "reject"), ou("http://255.255.255.255", "reject"), ou("https://100.100.100.200", "reject", True),
        ou("https://168.63.129.16", "reject", True), ou("http://metadata.google.internal", "reject"),
        ou("http://metadata.google.internal.", "reject"), ou("http://METADATA", "reject"), ou("http://instance-data", "reject"),
        ou("http://8.8.8.8:11434", "reject"), ou("http://203.0.113.10:11434", "reject", True), ou("http://100.64.0.1:11434", "reject"),
        ou("http://user:pass@127.0.0.1:11434", "reject"), ou("http://127.0.0.1:11434/api", "reject"),
        ou("http://127.0.0.1:11434?x=1", "reject"), ou("http://127.0.0.1:11434#f", "reject"),
        ou("http://2130706433:11434", "reject"), ou("http://127.1:11434", "reject"), ou("http://0x7f.0.0.1:11434", "reject"),
        ou("http://010.0.0.1:11434", "reject"), ou("http://127.0.0.1:0", "reject"), ou("http://127.0.0.1:99999", "reject"),
        ou("http://127.0.0.1:", "reject"), ou("http://127.0.0.1:11a", "reject"), ou("http://[fe80::1%25eth0]:11434", "reject"),
        ou("http://exa mple:11434", "reject"), ou("http://a..b:11434", "reject"), ou("http://-bad:11434", "reject"),
        ou("http://127.0.0.1\\@evil:11434", "reject"), ou("http://[::1:11434", "reject"), ou("http://[127.0.0.1]:11434", "reject"),
        ou("http://::1:11434", "reject"), ou("http://" + "a" * 64 + ":11434", "reject"),
    ],
    "addresses": [
        oa("127.0.0.1", "allow"), oa("127.8.9.10", "allow"), oa("::1", "allow"), oa("10.1.2.3", "allow"),
        oa("172.16.0.1", "allow"), oa("172.31.255.255", "allow"), oa("192.168.0.1", "allow"), oa("fd12::1", "allow"),
        oa("::ffff:127.0.0.1", "allow"), oa("172.32.0.1", "deny"), oa("172.15.255.255", "deny"),
        oa("169.254.169.254", "deny"), oa("169.254.169.254", "deny", "https", True), oa("fe80::1", "deny"),
        oa("fd00:ec2::254", "deny", "https", True), oa("0.0.0.0", "deny"), oa("0.1.2.3", "deny"), oa("::", "deny"),
        oa("224.0.0.1", "deny"), oa("ff02::1", "deny"), oa("240.0.0.1", "deny"), oa("255.255.255.255", "deny"),
        oa("::ffff:169.254.169.254", "deny", "https", True), oa("64:ff9b::a9fe:a9fe", "deny", "https", True),
        oa("100.100.100.200", "deny", "https", True), oa("168.63.129.16", "deny", "https", True),
        oa("100.64.0.1", "deny"), oa("8.8.8.8", "deny"), oa("8.8.8.8", "deny", "http", True),
        oa("8.8.8.8", "allow", "https", True), oa("64:ff9b::808:808", "allow", "https", True),
        oa("2001:4860:4860::8888", "deny"), oa("2001:4860:4860::8888", "allow", "https", True),
    ],
}

# Windows CPU utilisation from two GetSystemTimes samples (NODE-SPEC section 8.1). Times are 100 ns ticks;
# kernel time includes idle time. expect = percent busy, or -1 for "no new reading" (keep the previous value).
def cu(name, prev, cur, expect):
    return {"name": name, "prev": dict(zip(("idle", "kernel", "user"), prev)),
            "cur": dict(zip(("idle", "kernel", "user"), cur)), "expect": expect}
v["cpu_util_windows"] = [
    cu("half busy", (0, 0, 0), (50, 80, 20), 50.0),
    cu("fully busy", (1000, 2000, 500), (1000, 2600, 400 + 500), 100.0),
    cu("idle", (0, 0, 0), (100, 100, 0), 0.0),
    cu("quarter busy", (400, 1000, 200), (700, 1300, 300), 25.0),
    cu("no time passed", (5, 10, 2), (5, 10, 2), -1),
    cu("counter went backwards", (500, 1000, 100), (400, 1100, 150), -1),
    cu("idle larger than total", (0, 0, 0), (120, 100, 0), -1),
    # ~1 year of uptime on 16 cores; stays below 2^53 so JSON doubles are exact in every language.
    cu("large counters", (2000000000000000, 4000000000000000, 500000000000000),
       (2000000000750000, 4000000000800000, 500000000200000), 25.0),
]

# Output-token cap (NODE-SPEC section 7; CWE-770). options.max_tokens -> the num_predict the node sends to Ollama,
# given config max_output_tokens = limit. expect = the integer sent, or "invalid_argument".
def mt(name, options, expect, limit=4096):
    return {"name": name, "options": options, "limit": limit, "expect": expect}
v["max_tokens"] = [
    mt("absent uses the limit", {}, 4096), mt("null uses the limit", {"max_tokens": None}, 4096),
    mt("small value kept", {"max_tokens": 100}, 100), mt("limit kept", {"max_tokens": 4096}, 4096),
    mt("above limit clamped", {"max_tokens": 5000}, 4096), mt("huge clamped", {"max_tokens": 1e15}, 4096),
    mt("huge exponent clamped", {"max_tokens": 1e30}, 4096), mt("integral float accepted", {"max_tokens": 5.0}, 5),
    mt("one", {"max_tokens": 1}, 1), mt("other limit", {"max_tokens": 900}, 512, 512),
    mt("zero refused", {"max_tokens": 0}, "invalid_argument"), mt("minus one refused", {"max_tokens": -1}, "invalid_argument"),
    mt("fraction refused", {"max_tokens": 5.5}, "invalid_argument"), mt("string refused", {"max_tokens": "100"}, "invalid_argument"),
    mt("bool refused", {"max_tokens": True}, "invalid_argument"), mt("list refused", {"max_tokens": [1]}, "invalid_argument"),
    mt("object refused", {"max_tokens": {"n": 1}}, "invalid_argument"),
]

# Memory readings for resource admission (NODE-SPEC section 8.2). -1 = unknown (the memory check is then skipped).
# linux: /proc/meminfo text -> MemTotal / MemAvailable bytes. vm_stat: macOS `vm_stat` text -> available bytes.
# reading: (total, available) -> ram_util_pct and the available bytes used for mem_free_bytes.
MI = "MemTotal:       16314336 kB\nMemFree:         1234567 kB\nMemAvailable:    8157168 kB\nBuffers:          123456 kB\n"
VM = ("Mach Virtual Memory Statistics: (page size of 16384 bytes)\nPages free:                               10000.\n"
      "Pages active:                            200000.\nPages inactive:                          30000.\n"
      "Pages speculative:                         5000.\nPages throttled:                              0.\n")
v["meminfo"] = {
    "linux": [
        {"name": "normal", "text": MI, "expect": {"total_bytes": 16314336 * 1024, "available_bytes": 8157168 * 1024}},
        {"name": "missing MemAvailable", "text": "MemTotal: 1000 kB\nMemFree: 500 kB\n", "expect": {"total_bytes": 1024000, "available_bytes": -1}},
        {"name": "empty", "text": "", "expect": {"total_bytes": -1, "available_bytes": -1}},
        {"name": "not a number", "text": "MemTotal: 1000 kB\nMemAvailable: abc kB\n", "expect": {"total_bytes": 1024000, "available_bytes": -1}},
        {"name": "negative", "text": "MemTotal: 1000 kB\nMemAvailable: -5 kB\n", "expect": {"total_bytes": 1024000, "available_bytes": -1}},
        {"name": "no unit", "text": "MemTotal: 1000\nMemAvailable: 500 kB\n", "expect": {"total_bytes": -1, "available_bytes": 512000}},
        {"name": "wrong unit", "text": "MemTotal: 1000 MB\nMemAvailable: 500 kB\n", "expect": {"total_bytes": -1, "available_bytes": 512000}},
        {"name": "extra field", "text": "MemTotal: 1000 kB x\nMemAvailable: 500 kB\n", "expect": {"total_bytes": -1, "available_bytes": 512000}},
        {"name": "16 digits refused", "text": "MemTotal: 1000000000000000 kB\nMemAvailable: 500 kB\n", "expect": {"total_bytes": -1, "available_bytes": 512000}},
        {"name": "2^53 or more refused", "text": "MemTotal: 8796093022208 kB\nMemAvailable: 8796093022207 kB\n", "expect": {"total_bytes": -1, "available_bytes": 8796093022207 * 1024}},
        {"name": "first duplicate wins", "text": "MemTotal: 1000 kB\nMemTotal: 2000 kB\nMemAvailable: 500 kB\nMemAvailable: 9 kB\n", "expect": {"total_bytes": 1024000, "available_bytes": 512000}},
        {"name": "prefix name not matched", "text": "MemTotalX: 1000 kB\nXMemAvailable: 500 kB\n", "expect": {"total_bytes": -1, "available_bytes": -1}},
        {"name": "crlf and tabs", "text": "MemTotal:\t1000 kB\r\nMemAvailable:\t500 kB\r\n", "expect": {"total_bytes": 1024000, "available_bytes": 512000}},
    ],
    "vm_stat": [
        {"name": "normal 16k pages", "text": VM, "expect_available_bytes": (10000 + 30000 + 5000) * 16384},
        {"name": "4k pages", "text": VM.replace("16384", "4096"), "expect_available_bytes": (10000 + 30000 + 5000) * 4096},
        {"name": "missing speculative", "text": VM.replace("Pages speculative:                         5000.\n", ""), "expect_available_bytes": -1},
        {"name": "missing header", "text": VM.split("\n", 1)[1], "expect_available_bytes": -1},
        {"name": "page size zero", "text": VM.replace("16384", "0"), "expect_available_bytes": -1},
        {"name": "page size too big", "text": VM.replace("16384", "2097152"), "expect_available_bytes": -1},
        {"name": "not a number", "text": VM.replace("10000.", "1x000."), "expect_available_bytes": -1},
        {"name": "no trailing dot ok", "text": VM.replace("10000.", "10000"), "expect_available_bytes": (10000 + 30000 + 5000) * 16384},
        {"name": "2^53 or more refused", "text": VM.replace("10000.", "999999999999999."), "expect_available_bytes": -1},
        {"name": "empty", "text": "", "expect_available_bytes": -1},
    ],
    "reading": [
        {"name": "half used", "total_bytes": 1000, "available_bytes": 500, "expect": {"ram_util_pct": 50.0, "available_bytes": 500}},
        {"name": "all free", "total_bytes": 1000, "available_bytes": 1000, "expect": {"ram_util_pct": 0.0, "available_bytes": 1000}},
        {"name": "none free", "total_bytes": 1000, "available_bytes": 0, "expect": {"ram_util_pct": 100.0, "available_bytes": 0}},
        {"name": "available above total clamped", "total_bytes": 1000, "available_bytes": 4000, "expect": {"ram_util_pct": 0.0, "available_bytes": 1000}},
        {"name": "total unknown", "total_bytes": -1, "available_bytes": 500, "expect": {"ram_util_pct": 0.0, "available_bytes": -1}},
        {"name": "total zero", "total_bytes": 0, "available_bytes": 0, "expect": {"ram_util_pct": 0.0, "available_bytes": -1}},
        {"name": "available unknown", "total_bytes": 1000, "available_bytes": -1, "expect": {"ram_util_pct": 0.0, "available_bytes": -1}},
        {"name": "real numbers", "total_bytes": 16314336 * 1024, "available_bytes": 8157168 * 1024, "expect": {"ram_util_pct": 50.0, "available_bytes": 8157168 * 1024}},
        {"name": "third used", "total_bytes": 3000, "available_bytes": 2000, "expect": {"ram_util_pct": 100 / 3, "available_bytes": 2000}},
    ],
}

# NODE-SPEC 11: reconnect backoff with equal jitter and the retry rule for terminal events and command results.
# delay = backoff * (0.5 + r / 2), r uniform in [0, 1); next = min(60, 2 * backoff). status 0 = network error.
v["backoff"] = {
    "delay": [{"backoff_s": b, "r": r, "delay_s": b * (0.5 + r / 2)} for b in (1.0, 2.0, 60.0) for r in (0.0, 0.5, 0.999)],
    "next": [{"backoff_s": b, "next_s": min(60.0, 2 * b)} for b in (1.0, 2.0, 16.0, 32.0, 60.0)],
    "retry": [{"status": s, "retry": s == 0 or s == 429 or 500 <= s <= 599}
              for s in (0, 200, 204, 301, 400, 401, 403, 404, 409, 413, 429, 500, 502, 503, 504, 599)],
    "attempts": 3,
    "retry_delays_s": [0.5, 1.0],
    "shutdown_grace_s": 5.0,
}

# NODE-SPEC 3.1: how a SignedEnvelope is parsed, in the order of its checks. Each case starts from "base" (a validly
# signed envelope whose nonce has hex letters), sets and removes fields, and is verified at "now" by a fresh verifier
# for gateway "gw-1". When "first" is present, base with "first" set is verified first by the same verifier and must
# pass. expect "ok" = the command is returned. A decode error of the whole envelope counts as invalid_argument.
ec_payload = json.dumps({"command_id": "c2", "type": "health_check", "health_check": {}}, separators=(",", ":")).encode()
ec_nonce = bytes.fromhex("a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6")
ec_base = {"gateway_id": "gw-1", "issued_at_unix": 1000, "expires_at_unix": 1100, "nonce_hex": ec_nonce.hex(),
           "payload_b64": base64.b64encode(ec_payload).decode(),
           "signature_hex": gk.sign(env_bytes("gw-1", 1000, 1100, ec_nonce, ec_payload)).hex()}
EC_FIELDS = ["payload_b64", "signature_hex", "gateway_id", "issued_at_unix", "expires_at_unix", "nonce_hex"]
I64_MIN, I64_MAX = -(2 ** 63), 2 ** 63 - 1

def ec(name, expect, set=None, remove=(), first=None):
    c = {"name": name, "set": set or {}, "remove": list(remove), "expect": expect}
    if first is not None:
        c["first"] = first
    return c

v["envelope_cases"] = {
    "gateway_public_key_hex": gpub.hex(), "gateway_id": "gw-1", "now": 1010, "base": ec_base,
    "cases": [ec("valid", "ok")]
    + [ec("missing " + k, "invalid_argument", remove=[k]) for k in EC_FIELDS]
    + [ec("null " + k, "invalid_argument", set={k: None}) for k in EC_FIELDS]
    + [
        ec("key in another case", "invalid_argument", set={"Signature_Hex": ec_base["signature_hex"]}, remove=["signature_hex"]),
        ec("issued_at_unix as a string", "invalid_argument", set={"issued_at_unix": "1000"}),
        ec("issued_at_unix with a fraction", "invalid_argument", set={"issued_at_unix": 1000.5}),
        ec("issued_at_unix as a boolean", "invalid_argument", set={"issued_at_unix": True}),
        ec("expires_at_unix as a string", "invalid_argument", set={"expires_at_unix": "1100"}),
        ec("expires_at_unix above the signed 64-bit range", "invalid_argument", set={"expires_at_unix": 2 ** 64 - 1}),
        ec("gateway_id as a number", "invalid_argument", set={"gateway_id": 7}),
        ec("signature_hex as a number", "invalid_argument", set={"signature_hex": 7}),
        ec("payload_b64 as a number", "invalid_argument", set={"payload_b64": 7}),
        ec("nonce_hex of odd length", "invalid_argument", set={"nonce_hex": ec_base["nonce_hex"][:-1]}),
        ec("nonce_hex not hex", "invalid_argument", set={"nonce_hex": "zz" + ec_base["nonce_hex"][2:]}),
        ec("nonce_hex with a space", "invalid_argument", set={"nonce_hex": ec_base["nonce_hex"][:2] + " " + ec_base["nonce_hex"][2:]}),
        ec("signature_hex with a space", "invalid_argument", set={"signature_hex": ec_base["signature_hex"][:2] + " " + ec_base["signature_hex"][2:]}),
        ec("payload_b64 without padding", "invalid_argument", set={"payload_b64": ec_base["payload_b64"].rstrip("=")}),
        ec("payload_b64 with a newline", "invalid_argument", set={"payload_b64": ec_base["payload_b64"] + "\n"}),
        ec("payload_b64 with a space", "invalid_argument", set={"payload_b64": " " + ec_base["payload_b64"]}),
        ec("payload_b64 with non-zero padding bits", "invalid_argument", set={"payload_b64": ec_base["payload_b64"][:-2] + "1="}),
        ec("other gateway", "untrusted_gateway", set={"gateway_id": "gw-2"}),
        ec("expires equals issued", "ttl_too_long", set={"expires_at_unix": 1000}),
        ec("ttl difference overflows (issued at the 64-bit minimum)", "ttl_too_long", set={"issued_at_unix": I64_MIN}),
        ec("ttl difference overflows (expires at the 64-bit maximum)", "ttl_too_long", set={"issued_at_unix": -1, "expires_at_unix": I64_MAX}),
        ec("from the future", "from_future", set={"issued_at_unix": 1041, "expires_at_unix": 1100}),
        ec("expired", "expired", set={"issued_at_unix": 900, "expires_at_unix": 1010}),
        ec("empty signature_hex", "bad_signature", set={"signature_hex": ""}),
        ec("nonce shorter than 8 bytes", "bad_signature", set={"nonce_hex": ec_base["nonce_hex"][:14]}),
        ec("upper-case hex is the same envelope", "ok", set={"nonce_hex": ec_base["nonce_hex"].upper(), "signature_hex": ec_base["signature_hex"].upper()}),
        ec("replay", "replay", first={}),
        ec("replay with the nonce hex in upper case", "replay", set={"nonce_hex": ec_base["nonce_hex"].upper()}, first={}),
        ec("replay with the nonce hex in lower case", "replay", first={"nonce_hex": ec_base["nonce_hex"].upper()}),
    ],
}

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

# pull_quota (NODE-SPEC section 4.1; CWE-400, CWE-770): the model disk quota for load_model pulls.
# Each case runs the quota steps in order: start(quota_bytes, used_bytes), then feed() each Ollama /api/pull
# progress object until a verdict, then finish(used_after). "stop_at" is the index of the event that stopped the
# pull (null when no event did). quota_bytes = floor(max_model_disk_gb * 2^30); 0 means no quota (pulls refused).
GIB = 1 << 30
def pq(name, quota, used, events, expect, stop_at=None, used_after=None):
    return {"name": name, "quota_bytes": quota, "used_bytes": used, "events": events, "used_after": used_after,
            "expect": expect, "stop_at": stop_at}
def layer(d, total, done=0):
    return {"status": "pulling " + d[:12], "digest": "sha256:" + d, "total": total, "completed": done}
MANIFEST, VERIFY, WRITE, OK = ({"status": "pulling manifest"}, {"status": "verifying sha256 digest"},
                               {"status": "writing manifest"}, {"status": "success"})
LA, LB, LC = "a" * 64, "b" * 64, "c" * 64
v["pull_quota"] = [
    pq("no quota refuses every pull", 0, 0, [MANIFEST, OK], "disk_quota_unset", used_after=0),
    pq("installed models already at the quota", 10 * GIB, 10 * GIB, [MANIFEST, OK], "disk_quota_exceeded", used_after=10 * GIB),
    pq("installed models above the quota", 10 * GIB, 11 * GIB, [MANIFEST, OK], "disk_quota_exceeded", used_after=11 * GIB),
    pq("fits", 10 * GIB, 1 * GIB, [MANIFEST, layer(LA, 2 * GIB), layer(LA, 2 * GIB, GIB), layer(LA, 2 * GIB, 2 * GIB),
                                   layer(LB, 1024, 1024), VERIFY, WRITE, OK], "ok", used_after=3 * GIB + 1024),
    pq("first layer alone exceeds", 2 * GIB, 1 * GIB, [MANIFEST, layer(LA, GIB + GIB // 2), OK], "disk_quota_exceeded", 1),
    pq("second layer crosses the quota", 4 * GIB, 1 * GIB, [MANIFEST, layer(LA, 2 * GIB), layer(LB, GIB + 1), OK],
       "disk_quota_exceeded", 2),
    pq("exact fit is allowed", 4 * GIB, 1 * GIB, [MANIFEST, layer(LA, 2 * GIB), layer(LB, GIB), VERIFY, WRITE, OK], "ok",
       used_after=4 * GIB),
    pq("repeated reports of one layer count once", 3 * GIB // 2, 0, [layer(LA, GIB), layer(LA, GIB, GIB // 2),
                                                                   layer(LA, GIB, GIB), OK], "ok", used_after=GIB),
    pq("a layer's largest total counts", 3 * GIB // 2, 0, [layer(LA, GIB), layer(LA, 2 * GIB), OK], "disk_quota_exceeded", 1),
    pq("a smaller later total does not shrink a layer", 3 * GIB // 2, 0, [layer(LA, GIB), layer(LA, GIB // 4),
                                                                        layer(LB, GIB // 2 + 1), OK], "disk_quota_exceeded", 2),
    pq("error line fails the pull", 10 * GIB, 0, [MANIFEST, layer(LA, GIB), {"error": "pull model manifest: file does not exist"}],
       "pull_failed", 2),
    pq("stream without success fails", 10 * GIB, 0, [MANIFEST, layer(LA, GIB), VERIFY], "pull_failed", used_after=GIB),
    pq("empty stream fails", 10 * GIB, 0, [], "pull_failed", used_after=0),
    pq("more than 64 layers fails", 10 * GIB, 0, [layer("%064x" % i, 1) for i in range(65)] + [OK], "pull_failed", 64),
    pq("64 layers are allowed", 10 * GIB, 0, [layer("%064x" % i, 1) for i in range(64)] + [OK], "ok", used_after=64),
    pq("negative total does not lower the sum", 2 * GIB, GIB, [{"digest": "sha256:" + LA, "total": -5 * GIB}, layer(LB, GIB + 1),
                                                               OK], "disk_quota_exceeded", 1),
    pq("string total is ignored", 2 * GIB, GIB, [{"digest": "sha256:" + LA, "total": "99999999999"}, OK], "ok", used_after=GIB),
    pq("boolean total is ignored", 2 * GIB, GIB, [{"digest": "sha256:" + LA, "total": True}, OK], "ok", used_after=GIB),
    pq("non-string digest is ignored", 2 * GIB, GIB, [{"digest": 7, "total": 5 * GIB}, OK], "ok", used_after=GIB),
    pq("fractional total is floored", 10, 0, [{"digest": "sha256:" + LA, "total": 10.9}, OK], "ok", used_after=10),
    pq("huge total exceeds every quota", 1 << 50, 0, [{"digest": "sha256:" + LA, "total": 1e300}], "disk_quota_exceeded", 0),
    pq("error after success still fails", 10 * GIB, 0, [OK, {"error": "late"}], "pull_failed", 1),
    pq("empty error string fails", 10 * GIB, 0, [MANIFEST, {"error": ""}, OK], "pull_failed", 1),
    pq("null error is not an error", 10 * GIB, 0, [{"status": "pulling manifest", "error": None}, OK], "ok", used_after=0),
    pq("models after the pull above the quota", 4 * GIB, 1 * GIB, [MANIFEST, layer(LA, GIB), OK], "disk_quota_exceeded",
       used_after=4 * GIB + 1),
    pq("models after the pull at the quota", 4 * GIB, 1 * GIB, [MANIFEST, layer(LA, GIB), OK], "ok", used_after=4 * GIB),
    pq("status other than success is not success", 10 * GIB, 0, [{"status": "Success"}], "pull_failed", used_after=0),
]

out = pathlib.Path(__file__).with_name("vectors.json")
out.write_text(json.dumps(v, indent=1) + "\n")
print("wrote", out, len(v["policy"]), "policy cases")
