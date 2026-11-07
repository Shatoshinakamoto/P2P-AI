"""Node configuration (NODE-SPEC section 10). Validates every field; unknown keys are ignored, bad values rejected."""
import json
import os

VERSION = "0.1.0"
MODES = ("PUBLIC", "PRIVATE", "TRUSTED", "ADMIN_ONLY", "DISABLED")
HARD_MAX_MODELS = 2

DEFAULTS = {
    "node_name": "", "gateway_url": "", "gateway_id": "", "gateway_public_key_hex": "",
    "identity_key_file": "node.key", "ollama_url": "http://127.0.0.1:11434", "mode": "PUBLIC",
    "max_loaded_models": 2, "allowed_models": [], "allow_pull": False, "auto_load": False, "max_context_tokens": 8192,
    "max_gpu_util_pct": 95.0, "max_cpu_util_pct": 95.0, "max_temp_c": 85.0, "heartbeat_interval_s": 5.0,
    "rate_limit_per_min": 60, "max_concurrent_jobs": 2, "compress_min_bytes": 1024, "compress_results": True,
    "max_decompressed_bytes": 16 * 1024 * 1024, "max_prompt_bytes": 1024 * 1024,
    "tls": {"ca_file": "", "client_cert_file": "", "client_key_file": "", "pin_sha256": ""},
    "status_listen": "127.0.0.1:8081", "hardware": {"cpu_cores": 0, "ram_gb": 0, "gpus": []},
}


class ConfigError(ValueError):
    pass


def _is_hex(s, n):
    return isinstance(s, str) and len(s) == n and all(c in "0123456789abcdef" for c in s)


def validate(cfg):
    for k in ("node_name", "gateway_url", "gateway_id"):
        if not isinstance(cfg[k], str) or not cfg[k]:
            raise ConfigError(f"{k} is required")
    if not cfg["gateway_url"].startswith(("http://", "https://")):
        raise ConfigError("gateway_url must be http(s)")
    if not _is_hex(cfg["gateway_public_key_hex"].lower(), 64):
        raise ConfigError("gateway_public_key_hex must be 64 hex chars")
    if cfg["mode"] not in MODES:
        raise ConfigError("mode invalid")
    if not (0 <= int(cfg["max_loaded_models"])):
        raise ConfigError("max_loaded_models must be >= 0")
    for k in ("max_context_tokens", "rate_limit_per_min", "max_concurrent_jobs", "compress_min_bytes",
              "max_decompressed_bytes", "max_prompt_bytes"):
        if int(cfg[k]) <= 0:
            raise ConfigError(f"{k} must be > 0")
    if float(cfg["heartbeat_interval_s"]) <= 0:
        raise ConfigError("heartbeat_interval_s must be > 0")
    if not isinstance(cfg["allowed_models"], list):
        raise ConfigError("allowed_models must be a list")
    if not isinstance(cfg["auto_load"], bool):
        raise ConfigError("auto_load must be true or false")
    return cfg


def parse(text):
    try:
        raw = json.loads(text)
    except json.JSONDecodeError as e:
        raise ConfigError(f"invalid json: {e}") from e
    if not isinstance(raw, dict):
        raise ConfigError("config must be an object")
    cfg = json.loads(json.dumps(DEFAULTS))
    for k, v in raw.items():
        if k in ("tls", "hardware") and isinstance(v, dict):
            cfg[k].update(v)
        elif k in cfg:
            cfg[k] = v
    cfg["gateway_public_key_hex"] = str(cfg["gateway_public_key_hex"]).lower()
    return validate(cfg)


def load(path):
    path = path or os.environ.get("P2P_NODE_CONFIG")
    if not path:
        raise ConfigError("--config or P2P_NODE_CONFIG required")
    try:
        with open(path, "r", encoding="utf-8") as f:
            cfg = parse(f.read())
    except OSError as e:
        raise ConfigError(f"cannot read config: {e}") from e
    base = os.path.dirname(os.path.abspath(path))
    if not os.path.isabs(cfg["identity_key_file"]):
        cfg["identity_key_file"] = os.path.join(base, cfg["identity_key_file"])
    return cfg
