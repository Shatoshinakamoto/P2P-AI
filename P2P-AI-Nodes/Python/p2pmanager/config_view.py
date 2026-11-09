"""Read-only, redacted view of a node's ``node.json`` for the dashboard.

Inputs: path of the node config file (chosen by the person running the manager). Output: a dict of display-safe
settings plus a validation result. Trust boundary: the file is local and owned by the user, but its content is still
parsed defensively.

Security controls:
- Allow-list of displayable keys (CWE-200). File *paths* for the identity key, enrollment token and TLS files are
  shown so the user can see where they live, but their contents are never opened here, so key material and the
  enrollment token can never be displayed (GUI-PLAN phase 3 "never display key material"; NIST SC-12).
- Validation reuses the node's own rules (``p2pnode.config.parse``) so the GUI shows exactly the error the daemon
  would report (gui-roadmap "same validation as the CLI"; ASVS V5.1).
- File size cap of 1 MiB before parsing (CWE-400). Errors are short strings (CWE-209).

Dependencies: standard library plus the sibling ``p2pnode.config`` module (stdlib-only itself).
"""
import os

from p2pnode import config as node_config

MAX_CONFIG_BYTES = 1024 * 1024

# Keys shown on the dashboard. Everything else (unknown keys included) is dropped.
DISPLAY_KEYS = (
    "node_name", "gateway_url", "gateway_id", "gateway_public_key_hex", "identity_key_file", "enroll_token_file",
    "ollama_url", "mode", "max_loaded_models", "allowed_models", "allow_pull", "auto_load", "max_context_tokens",
    "max_gpu_util_pct", "max_cpu_util_pct", "max_temp_c", "max_ram_util_pct", "heartbeat_interval_s", "rate_limit_per_min",
    "max_concurrent_jobs", "status_listen",
)


def read(path):
    """Load ``path`` and return ``{"path", "valid", "error", "settings", "status_listen"}``.

    Args:
        path (str): node.json location.
    Returns:
        dict: ``settings`` holds only DISPLAY_KEYS. ``status_listen`` is the value the manager should poll (the
        node default ``127.0.0.1:8081`` when the file cannot be read).
    Security: never opens the key/token files the config points to; see module header.
    """
    result = {"path": os.path.abspath(path), "valid": False, "error": None, "settings": {},
              "status_listen": node_config.DEFAULTS["status_listen"]}
    try:
        if os.path.getsize(path) > MAX_CONFIG_BYTES:
            result["error"] = "config file is larger than 1 MiB"
            return result
        with open(path, "r", encoding="utf-8") as f:
            text = f.read()
    except (OSError, UnicodeDecodeError):
        result["error"] = "cannot read config file"
        return result
    try:
        cfg = node_config.parse(text)
        result["valid"] = True
    except (node_config.ConfigError, TypeError, ValueError) as e:
        # The node's own messages are short and fixed ("gateway_url must be http(s)"); json errors include a
        # position only. Cap the length anyway.
        result["error"] = str(e)[:200]
        cfg = _best_effort(text)
    result["settings"] = {k: cfg.get(k) for k in DISPLAY_KEYS if k in cfg}
    sl = cfg.get("status_listen")
    if isinstance(sl, str):
        result["status_listen"] = sl
    return result


def _best_effort(text):
    """Return the raw top-level object for display when validation failed (empty dict if it is not JSON)."""
    import json
    try:
        raw = json.loads(text)
    except ValueError:
        return {}
    return raw if isinstance(raw, dict) else {}
