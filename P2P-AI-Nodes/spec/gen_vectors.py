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
# gzip with a fixed header, so the file is the same whichever Python build writes it: byte 9 of a gzip stream names
# the operating system of the writer (10 on the Windows build that wrote the first vectors, 255 since Python 3.13).
# It carries no data; every decoder ignores it.
def gz(data):
    out = bytearray(gzip.compress(data, mtime=0))
    out[9] = 10
    return bytes(out)
v["compression"] = {"plain_utf8": text.decode(), "gzip_b64": base64.b64encode(gz(text)).decode(),
                    "plain_sha256": hashlib.sha256(text).hexdigest(),
                    "bomb_gzip_b64": base64.b64encode(gz(b"\0" * 5_000_000)).decode(),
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

# Idle-time self-training (NODE-SPEC sections 3.2 `eval_job` and 10 `self_training`; ADR-023 slices S2a and S2c;
# CWE-636, CWE-770, CWE-1287). Every node language runs these cases, so the opt-in, the idle detector and the limits
# of the eval worker behave the same everywhere.
#   defaults       the `self_training` block with every default (enabled stays false).
#   config         json = the raw JSON text of the `self_training` value in node.json; ok = whether the node starts.
#   windows        minute = local minutes after midnight (0-1439); expect = inside one of the ranges (none = always).
#   blockers       node = the node's own limits, self_training = the whole block, probe = one set of the node's own
#                  readings (minute = local minutes after midnight); expect = the idle_blocked_by tokens, in this order.
#   tracker        steps in order against one tracker that starts at local time `start`; at_s = seconds after start;
#                  spend_min = idle minutes booked just before the observation; ready / blocked_by / minutes_used =
#                  what the observation reports.
#   eval_job       body = the `eval_job` object of the command; ok = false means invalid_argument.
#   eval_answer    text = everything the backend generated; expect = the `text` the node returns (trimmed, at most
#                  400 bytes, never a split character).
#   eval_stop      blockers = the tokens of a fresh probe while an eval runs; expect = why the eval stops ("" = it
#                  keeps running: its own load does not count).
#   eval_probe     preempt_s -> every_ms, how often a running eval takes a full probe.
#   power_supply   Linux /sys/class/power_supply look-alike: supplies = directories with their small files (null =
#                  the directory cannot be read); expect = on battery "yes" | "no" | "unknown".
ST_DEF = {"enabled": False, "kinds": ["eval"], "idle_after_s": 600, "windows": [], "max_minutes_per_day": 180,
          "max_disk_gb": 20, "max_gpu_util_pct": 10, "allow_gpu_with_loaded_models": False,
          "require_no_user_input": True, "never_on_battery": True, "preempt_s": 10}
ST_ON = {**ST_DEF, "enabled": True}
ST_NODE = {"max_cpu_util_pct": 95, "max_ram_util_pct": 95, "max_temp_c": 85}
# A machine where every idle condition holds, at 03:00 local time.
ST_QUIET = {"active_jobs": 0, "sandbox_busy": False, "auto_load_busy": False, "idle_work_busy": False,
            "cpu_util_pct": 0, "ram_util_pct": 0, "gpu_util_pct": 0, "gpu_known": True, "loaded_models": 0,
            "temp_c": 0, "on_battery": "no", "user_input_age_s": 10000, "user_input_known": True,
            "minutes_used": 0, "disk_used_gb": 0, "minute": 180}
def stc(name, text, ok):
    return {"name": name, "json": text, "ok": ok}
def stw(name, windows, hhmm, expect):
    h, m = hhmm.split(":")
    return {"name": name, "windows": windows, "minute": int(h) * 60 + int(m), "expect": expect}
def stb(name, expect, node=None, st=None, **probe):
    return {"name": name, "node": {**ST_NODE, **(node or {})}, "self_training": {**ST_ON, **(st or {})},
            "probe": {**ST_QUIET, **probe}, "expect": expect}
def ste(name, ok, **over):
    body = {"job_id": "ej1", "model_digest": "1" * 64, "tasks": [{"id": "a1", "prompt": "What is 2+2?"}], "max_tokens": 32}
    body.update(over)
    return {"name": name, "body": {k: x for k, x in body.items() if x is not ...}, "ok": ok}
def stt(*pairs):
    return [{"id": i, "prompt": p} for i, p in pairs]
NINE = ",".join(['"01:00-02:00"'] * 9)
v["self_training"] = {
    "defaults": ST_DEF,
    "config": [
        stc("empty block keeps every default", '{}', True),
        stc("only the switch", '{"enabled":true}', True),
        stc("every key at a limit", '{"enabled":true,"kinds":["eval","train"],"idle_after_s":60,"windows":["22:00-07:00","12:30-13:00"],'
            '"max_minutes_per_day":1440,"max_disk_gb":0,"max_gpu_util_pct":100,"preempt_s":120}', True),
        stc("upper limits", '{"idle_after_s":86400,"max_minutes_per_day":1,"max_disk_gb":1048576,"max_gpu_util_pct":0,"preempt_s":1}', True),
        stc("disabled may list no kind", '{"enabled":false,"kinds":[]}', True),
        stc("fail-closed rules switched off", '{"enabled":true,"never_on_battery":false,"require_no_user_input":false,'
            '"allow_gpu_with_loaded_models":true}', True),
        stc("fractional caps where a number is allowed", '{"max_disk_gb":0.5,"max_gpu_util_pct":12.5}', True),
        stc("eight windows", '{"windows":[' + ",".join(['"01:00-02:00"'] * 8) + ']}', True),
        stc("unknown key is ignored", '{"enabled":true,"future_key":{"x":1}}', True),
        stc("enabled without a kind", '{"enabled":true,"kinds":[]}', False),
        stc("repeated kind", '{"kinds":["eval","eval"]}', False),
        stc("unknown kind", '{"kinds":["lora"]}', False),
        stc("kinds not a list", '{"kinds":"eval"}', False),
        stc("kind not a string", '{"kinds":[1]}', False),
        stc("enabled as a string", '{"enabled":"yes"}', False),
        stc("enabled as a number", '{"enabled":1}', False),
        stc("block not an object", '[]', False),
        stc("block as a boolean", 'true', False),
        stc("idle_after_s below the range", '{"idle_after_s":59}', False),
        stc("idle_after_s above the range", '{"idle_after_s":86401}', False),
        stc("idle_after_s as a string", '{"idle_after_s":"600"}', False),
        stc("idle_after_s as a boolean", '{"idle_after_s":true}', False),
        stc("idle_after_s fractional", '{"idle_after_s":600.5}', False),
        stc("window without an end", '{"windows":["22:00"]}', False),
        stc("window with the same start and end", '{"windows":["22:00-22:00"]}', False),
        stc("window hour 24", '{"windows":["24:00-01:00"]}', False),
        stc("window hour with one digit", '{"windows":["9:00-10:00"]}', False),
        stc("window minute 60", '{"windows":["09:60-10:00"]}', False),
        stc("window with a sign", '{"windows":["+1:00-02:00"]}', False),
        stc("window minute with a sign", '{"windows":["01:+5-02:00"]}', False),
        stc("window with a leading space", '{"windows":[" 1:00-02:00"]}', False),
        stc("window with three times", '{"windows":["01:00-02:00-03:00"]}', False),
        stc("window with non-ASCII digits", '{"windows":["\\u0661\\u0662:00-13:00"]}', False),
        stc("window with seconds", '{"windows":["01:00:00-02:00:00"]}', False),
        stc("window not a string", '{"windows":[2200]}', False),
        stc("windows not a list", '{"windows":"22:00-07:00"}', False),
        stc("nine windows", '{"windows":[' + NINE + ']}', False),
        stc("max_minutes_per_day zero", '{"max_minutes_per_day":0}', False),
        stc("max_minutes_per_day above the range", '{"max_minutes_per_day":1441}', False),
        stc("max_minutes_per_day as a string", '{"max_minutes_per_day":"180"}', False),
        stc("max_disk_gb negative", '{"max_disk_gb":-1}', False),
        stc("max_disk_gb above the cap", '{"max_disk_gb":1e9}', False),
        stc("max_disk_gb as a string", '{"max_disk_gb":"20"}', False),
        stc("max_gpu_util_pct above 100", '{"max_gpu_util_pct":101}', False),
        stc("max_gpu_util_pct negative", '{"max_gpu_util_pct":-0.1}', False),
        stc("max_gpu_util_pct as a boolean", '{"max_gpu_util_pct":true}', False),
        stc("preempt_s zero", '{"preempt_s":0}', False),
        stc("preempt_s above the range", '{"preempt_s":121}', False),
        stc("preempt_s fractional", '{"preempt_s":1.5}', False),
        stc("never_on_battery as a string", '{"never_on_battery":"false"}', False),
        stc("require_no_user_input as a number", '{"require_no_user_input":0}', False),
        stc("allow_gpu_with_loaded_models as a string", '{"allow_gpu_with_loaded_models":"true"}', False),
    ],
    "windows": [
        stw("no window means always", [], "03:00", True),
        stw("wrap: at the start", ["22:00-07:00"], "22:00", True),
        stw("wrap: just before midnight", ["22:00-07:00"], "23:59", True),
        stw("wrap: at midnight", ["22:00-07:00"], "00:00", True),
        stw("wrap: last minute", ["22:00-07:00"], "06:59", True),
        stw("wrap: the end is outside", ["22:00-07:00"], "07:00", False),
        stw("wrap: midday", ["22:00-07:00"], "12:00", False),
        stw("wrap: just before the start", ["22:00-07:00"], "21:59", False),
        stw("plain: the start is inside", ["09:00-10:00"], "09:00", True),
        stw("plain: the end is outside", ["09:00-10:00"], "10:00", False),
        stw("plain: before", ["09:00-10:00"], "08:59", False),
        stw("second range matches", ["09:00-10:00", "12:30-13:00"], "12:45", True),
        stw("between two ranges", ["09:00-10:00", "12:30-13:00"], "11:00", False),
        stw("one minute long", ["23:59-00:00"], "23:59", True),
        stw("one minute long, after it", ["23:59-00:00"], "00:00", False),
    ],
    "blockers": [
        stb("quiet machine", []),
        stb("not opted in", ["disabled"], st={"enabled": False}),
        stb("inference job running", ["active_jobs"], active_jobs=1),
        stb("sandbox job running", ["sandbox_busy"], sandbox_busy=True),
        stb("background model load", ["auto_load"], auto_load_busy=True),
        stb("idle job running", ["idle_work"], idle_work_busy=True),
        stb("cpu at the limit", ["cpu_util"], cpu_util_pct=95),
        stb("cpu just below the limit", [], cpu_util_pct=94.9),
        stb("ram above the limit", ["ram_util"], ram_util_pct=96),
        stb("ram at the limit", ["ram_util"], ram_util_pct=95),
        stb("ram check off at 100", [], node={"max_ram_util_pct": 100}, ram_util_pct=99),
        stb("gpu above the idle cap", ["gpu_util"], gpu_util_pct=11),
        stb("gpu at the idle cap", [], gpu_util_pct=10),
        stb("gpu cap 0 and a little use", ["gpu_util"], st={"max_gpu_util_pct": 0}, gpu_util_pct=0.5),
        stb("no gpu figure and a model loaded", ["gpu_unknown_model_loaded"], gpu_known=False, loaded_models=1),
        stb("no gpu figure and nothing loaded", [], gpu_known=False),
        stb("no gpu figure, loaded model allowed", [], st={"allow_gpu_with_loaded_models": True}, gpu_known=False, loaded_models=2),
        stb("gpu figure known, loaded model", [], loaded_models=1),
        stb("temperature at the limit", ["temperature"], temp_c=85),
        stb("temperature unknown", [], temp_c=0),
        stb("temperature limit off", [], node={"max_temp_c": 0}, temp_c=99),
        stb("outside the windows", ["outside_windows"], st={"windows": ["09:00-17:00"]}),
        stb("inside a wrapping window", [], st={"windows": ["22:00-07:00"]}),
        stb("on battery", ["on_battery"], on_battery="yes"),
        stb("power source unknown", ["battery_unknown"], on_battery="unknown"),
        stb("battery rule off, source unknown", [], st={"never_on_battery": False}, on_battery="unknown"),
        stb("battery rule off, on battery", [], st={"never_on_battery": False}, on_battery="yes"),
        stb("recent user input", ["user_input"], user_input_age_s=30),
        stb("user input exactly idle_after_s ago", [], user_input_age_s=600),
        stb("user input unknown on this host", [], user_input_age_s=0, user_input_known=False),
        stb("user input rule off", [], st={"require_no_user_input": False}, user_input_age_s=1),
        stb("minute budget spent", ["minutes_budget"], minutes_used=180),
        stb("minute budget almost spent", [], minutes_used=179.9),
        stb("disk budget reached", ["disk_budget"], disk_used_gb=20),
        stb("disk budget 0 and no files", [], st={"max_disk_gb": 0}),
        stb("disk budget 0 and a file", ["disk_budget"], st={"max_disk_gb": 0}, disk_used_gb=0.001),
        stb("everything at once, in order",
            ["disabled", "active_jobs", "sandbox_busy", "auto_load", "idle_work", "cpu_util", "ram_util", "gpu_util",
             "temperature", "outside_windows", "on_battery", "user_input", "minutes_budget", "disk_budget"],
            st={"enabled": False, "windows": ["09:00-17:00"]}, active_jobs=2, sandbox_busy=True, auto_load_busy=True,
            idle_work_busy=True, cpu_util_pct=100, ram_util_pct=100, gpu_util_pct=100, temp_c=100, on_battery="yes",
            user_input_age_s=0, minutes_used=1000, disk_used_gb=100),
        stb("unknown gpu and unknown battery, in order", ["gpu_unknown_model_loaded", "battery_unknown"],
            gpu_known=False, loaded_models=1, on_battery="unknown"),
    ],
    "tracker": [
        {"name": "settles, a job resets the clock, the budget rolls over at midnight", "start": "2026-11-11T03:00:00",
         "self_training": ST_ON, "steps": [
             {"at_s": 0, "active_jobs": 0, "ready": False, "blocked_by": ["settling"], "minutes_used": 0},
             {"at_s": 599, "active_jobs": 0, "ready": False, "blocked_by": ["settling"], "minutes_used": 0},
             {"at_s": 600, "active_jobs": 0, "ready": True, "blocked_by": [], "minutes_used": 0},
             {"at_s": 601, "active_jobs": 1, "ready": False, "blocked_by": ["active_jobs"], "minutes_used": 0},
             {"at_s": 602, "active_jobs": 0, "ready": False, "blocked_by": ["settling"], "minutes_used": 0},
             {"at_s": 2000, "active_jobs": 0, "spend_min": 180, "ready": False, "blocked_by": ["minutes_budget"], "minutes_used": 180},
             {"at_s": 86400, "active_jobs": 0, "ready": False, "blocked_by": ["settling"], "minutes_used": 0},
             {"at_s": 86999, "active_jobs": 0, "ready": False, "blocked_by": ["settling"], "minutes_used": 0},
             {"at_s": 87000, "active_jobs": 0, "ready": True, "blocked_by": [], "minutes_used": 0},
         ]},
        {"name": "a window closes while the node is ready", "start": "2026-11-11T03:00:00",
         "self_training": {**ST_ON, "idle_after_s": 60, "windows": ["03:00-03:10"]}, "steps": [
             {"at_s": 0, "active_jobs": 0, "ready": False, "blocked_by": ["settling"], "minutes_used": 0},
             {"at_s": 60, "active_jobs": 0, "ready": True, "blocked_by": [], "minutes_used": 0},
             {"at_s": 599, "active_jobs": 0, "spend_min": 2.5, "ready": True, "blocked_by": [], "minutes_used": 2.5},
             {"at_s": 600, "active_jobs": 0, "ready": False, "blocked_by": ["outside_windows"], "minutes_used": 2.5},
             {"at_s": 86400, "active_jobs": 0, "ready": False, "blocked_by": ["settling"], "minutes_used": 0},
         ]},
        {"name": "minutes add up within one day", "start": "2026-11-11T03:00:00",
         "self_training": {**ST_ON, "idle_after_s": 60, "max_minutes_per_day": 10}, "steps": [
             {"at_s": 0, "active_jobs": 0, "spend_min": 4, "ready": False, "blocked_by": ["settling"], "minutes_used": 4},
             {"at_s": 60, "active_jobs": 0, "spend_min": 4, "ready": True, "blocked_by": [], "minutes_used": 8},
             {"at_s": 120, "active_jobs": 0, "spend_min": 2, "ready": False, "blocked_by": ["minutes_budget"], "minutes_used": 10},
         ]},
    ],
    "eval_job": [
        ste("smallest valid body", True),
        ste("sixteen tasks", True, tasks=stt(*[("t" + "x" * (i + 1), "p") for i in range(16)])),
        ste("prompt of 1000 bytes", True, tasks=stt(("a1", "p" * 1000))),
        ste("prompt of 500 two-byte characters", True, tasks=stt(("a1", "é" * 500))),
        ste("max_tokens 1", True, max_tokens=1),
        ste("max_tokens 256", True, max_tokens=256),
        ste("max_tokens as an integral float", True, max_tokens=32.0),
        ste("task id of 32 characters", True, tasks=stt(("a" * 32, "p"))),
        ste("task id with digits and underscore", True, tasks=stt(("arith_1", "p"), ("str_2", "q"))),
        ste("unknown keys are ignored", True, tasks=[{"id": "a1", "prompt": "p", "answer": "4"}], note="x"),
        ste("digest not hex", False, model_digest="nope"),
        ste("digest upper case", False, model_digest="A" * 64),
        ste("digest too long", False, model_digest="1" * 65),
        ste("digest missing", False, model_digest=...),
        ste("digest not a string", False, model_digest=1),
        ste("no tasks", False, tasks=[]),
        ste("seventeen tasks", False, tasks=stt(*[("t" + "x" * (i + 1), "p") for i in range(17)])),
        ste("tasks not a list", False, tasks="p"),
        ste("tasks missing", False, tasks=...),
        ste("task not an object", False, tasks=["p"]),
        ste("task id upper case", False, tasks=stt(("A1", "p"))),
        ste("task id with a path", False, tasks=stt(("../a", "p"))),
        ste("task id of 33 characters", False, tasks=stt(("a" * 33, "p"))),
        ste("task id empty", False, tasks=stt(("", "p"))),
        ste("task id with a trailing newline", False, tasks=stt(("a1\n", "p"))),
        ste("task id not a string", False, tasks=[{"id": 1, "prompt": "p"}]),
        ste("task id missing", False, tasks=[{"prompt": "p"}]),
        ste("duplicate task id", False, tasks=stt(("a1", "p"), ("a1", "q"))),
        ste("empty prompt", False, tasks=stt(("a1", ""))),
        ste("prompt of 1001 bytes", False, tasks=stt(("a1", "p" * 1001))),
        ste("prompt of 501 two-byte characters", False, tasks=stt(("a1", "é" * 501))),
        ste("prompt not a string", False, tasks=[{"id": "a1", "prompt": 5}]),
        ste("prompt missing", False, tasks=[{"id": "a1"}]),
        ste("second task invalid", False, tasks=stt(("a1", "p"), ("B2", "q"))),
        ste("max_tokens zero", False, max_tokens=0),
        ste("max_tokens 257", False, max_tokens=257),
        ste("max_tokens negative", False, max_tokens=-1),
        ste("max_tokens fractional", False, max_tokens=1.5),
        ste("max_tokens missing", False, max_tokens=...),
        ste("max_tokens as a string", False, max_tokens="32"),
        ste("max_tokens as a boolean", False, max_tokens=True),
        ste("max_tokens null", False, max_tokens=None),
    ],
    "eval_limits": {"max_tasks": 16, "max_prompt_bytes": 1000, "max_tokens": 256, "max_answer_bytes": 400,
                    "task_timeout_s": 120, "preempt_poll_ms": 100},
    "eval_answer": [
        {"name": "short answer", "text": "4", "expect": "4"},
        {"name": "white space around it", "text": "  \n\t4 \r\n", "expect": "4"},
        {"name": "inner white space kept", "text": " a  b\nc ", "expect": "a  b\nc"},
        {"name": "only white space", "text": " \n ", "expect": ""},
        {"name": "empty", "text": "", "expect": ""},
        {"name": "exactly 400 bytes", "text": "x" * 400, "expect": "x" * 400},
        {"name": "401 bytes cut to 400", "text": "x" * 401, "expect": "x" * 400},
        {"name": "long answer cut to 400", "text": "y" * 5000, "expect": "y" * 400},
        {"name": "trimmed before it is cut", "text": " " * 50 + "z" * 400 + " " * 50, "expect": "z" * 400},
        {"name": "two-byte characters fill 400 bytes", "text": "é" * 300, "expect": "é" * 200},
        {"name": "a split two-byte character is dropped", "text": "x" + "é" * 300, "expect": "x" + "é" * 199},
        {"name": "a split four-byte character is dropped", "text": "ab" + "\U0001F600" * 150, "expect": "ab" + "\U0001F600" * 99},
        {"name": "cut does not trim again", "text": ("é " * 300).strip(), "expect": "é " * 133},
    ],
    "eval_stop": [
        {"name": "nothing blocks", "blockers": [], "expect": ""},
        {"name": "its own slot", "blockers": ["idle_work"], "expect": ""},
        {"name": "its own cpu and gpu load", "blockers": ["idle_work", "cpu_util", "gpu_util"], "expect": ""},
        {"name": "its own loaded model on a host without a gpu figure", "blockers": ["idle_work", "gpu_unknown_model_loaded"], "expect": ""},
        {"name": "an inference job arrived", "blockers": ["active_jobs", "idle_work"], "expect": "preempted"},
        {"name": "a sandbox job arrived", "blockers": ["sandbox_busy", "idle_work"], "expect": "preempted"},
        {"name": "a model load started", "blockers": ["auto_load", "idle_work", "cpu_util"], "expect": "preempted"},
        {"name": "ram filled up", "blockers": ["idle_work", "ram_util"], "expect": "idle_lost"},
        {"name": "too hot", "blockers": ["idle_work", "cpu_util", "temperature"], "expect": "idle_lost"},
        {"name": "the window closed", "blockers": ["idle_work", "outside_windows"], "expect": "idle_lost"},
        {"name": "unplugged", "blockers": ["idle_work", "on_battery"], "expect": "idle_lost"},
        {"name": "power source became unknown", "blockers": ["idle_work", "battery_unknown"], "expect": "idle_lost"},
        {"name": "the user came back", "blockers": ["idle_work", "user_input"], "expect": "idle_lost"},
        {"name": "the day's minutes ran out", "blockers": ["idle_work", "minutes_budget"], "expect": "idle_lost"},
        {"name": "the disk budget ran out", "blockers": ["idle_work", "disk_budget"], "expect": "idle_lost"},
        {"name": "real work wins over a lost condition", "blockers": ["active_jobs", "idle_work", "on_battery"], "expect": "preempted"},
    ],
    "eval_probe": [{"preempt_s": s, "every_ms": ms} for s, ms in
                   ((1, 500), (2, 1000), (3, 1500), (4, 2000), (5, 2000), (10, 2000), (120, 2000))],
    "power_supply": [
        {"name": "directory cannot be read", "supplies": None, "expect": "unknown"},
        {"name": "empty directory (desktop, server, container)", "supplies": {}, "expect": "no"},
        {"name": "desktop with mains only", "supplies": {"AC": {"type": "Mains\n", "online": "1\n"}}, "expect": "no"},
        {"name": "laptop plugged in and charging", "supplies": {"AC": {"type": "Mains\n", "online": "1\n"},
                                                                "BAT0": {"type": "Battery\n", "status": "Charging\n"}}, "expect": "no"},
        {"name": "laptop unplugged", "supplies": {"AC": {"type": "Mains\n", "online": "0\n"},
                                                  "BAT0": {"type": "Battery\n", "status": "Discharging\n"}}, "expect": "yes"},
        {"name": "battery discharging although mains is online", "supplies": {"AC": {"type": "Mains\n", "online": "1\n"},
                                                                             "BAT0": {"type": "Battery\n", "status": "Discharging\n"}}, "expect": "yes"},
        {"name": "battery full, no mains entry", "supplies": {"BAT0": {"type": "Battery\n", "status": "Full\n"}}, "expect": "no"},
        {"name": "battery not charging, mains offline", "supplies": {"AC": {"type": "Mains\n", "online": "0\n"},
                                                                    "BAT0": {"type": "Battery\n", "status": "Not charging\n"}}, "expect": "no"},
        {"name": "usb power online", "supplies": {"usb": {"type": "USB\n", "online": "1\n"},
                                                  "BAT0": {"type": "Battery\n", "status": "Charging\n"}}, "expect": "no"},
        {"name": "second battery discharging", "supplies": {"BAT0": {"type": "Battery\n", "status": "Full\n"},
                                                           "BAT1": {"type": "Battery\n", "status": "Discharging\n"}}, "expect": "yes"},
        {"name": "battery without a status file", "supplies": {"BAT0": {"type": "Battery\n"}}, "expect": "no"},
        {"name": "wireless mouse battery on a desktop is not the machine's battery",
         "supplies": {"AC": {"type": "Mains\n", "online": "1\n"},
                      "hidpp_battery_0": {"type": "Battery\n", "scope": "Device\n", "status": "Discharging\n"}}, "expect": "no"},
        {"name": "peripheral battery alone", "supplies": {"hid-dev-battery": {"type": "Battery\n", "scope": "Device\n", "status": "Discharging\n"}},
         "expect": "no"},
        {"name": "system-scope battery discharging", "supplies": {"BAT0": {"type": "Battery\n", "scope": "System\n", "status": "Discharging\n"}},
         "expect": "yes"},
        {"name": "unknown supply type is ignored", "supplies": {"ucsi": {"type": "Wireless\n", "online": "1\n", "status": "Discharging\n"}},
         "expect": "no"},
        {"name": "status longer than the read cap is not a match", "supplies": {"BAT0": {"type": "Battery\n", "status": "Discharging" + "x" * 80 + "\n"}},
         "expect": "no"},
        {"name": "a plain file in the directory is ignored", "supplies": {"README": None, "BAT0": {"type": "Battery\n", "status": "Discharging\n"}},
         "expect": "yes"},
    ],
}

out = pathlib.Path(__file__).with_name("vectors.json")
out.write_text(json.dumps(v, indent=1) + "\n")
print("wrote", out, len(v["policy"]), "policy cases")
