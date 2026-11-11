"""Change a node's ``node.json`` and enrollment-token file from the dashboard.

Inputs: JSON sent by the dashboard (untrusted until checked: it crosses the browser-to-manager boundary even
though the browser is local). Outputs: the updated config file and, optionally, an owner-only token file.

Security controls:
- Allow-list of editable keys, each with a type, range or pattern (``FIELDS``); anything else is rejected, so the
  browser cannot change file paths (identity key, TLS files, token file location), the status address, or keys it
  does not know (CWE-20, CWE-915 mass assignment, ASVS V5.1). The merged result is then checked again by the node's
  own validator (``p2pnode.config.parse``), so the GUI never writes a file the node would refuse.
- Strict types: ``true`` is not accepted where a number is expected, numbers must be finite (CWE-1287).
- Writes are atomic (temporary file in the same folder, fsync, ``os.replace``) so a crash cannot leave a truncated
  config, and new files are created owner-only (0600 on POSIX; on Windows they inherit the folder's ACL, and the
  installer puts the folder in the user's profile) (CWE-732, NIST SC-28). A symlink at the target is refused
  (CWE-59).
- The enrollment token is checked with the node's rules (16-512 visible ASCII characters) and written to its own
  owner-only file; it is never returned, logged, or put in ``node.json`` (CWE-798, CWE-532).

Dependencies: standard library plus the sibling ``p2pnode.config`` module.
"""
import json
import math
import os
import re
import tempfile

from p2pnode import config as node_config

MAX_BODY_BYTES = 64 * 1024
# A file name, not a secret (bandit B105 false positive).
TOKEN_FILE_NAME = "enroll.token"  # nosec B105
_MODEL_NAME = re.compile(r"^[A-Za-z0-9._:/-]{1,128}$")
_ID = re.compile(r"^[A-Za-z0-9._:-]{1,128}$")
_HEX64 = re.compile(r"^[0-9a-fA-F]{64}$")

# Editable keys: (type, constraints, label). Sent to the browser so the form and the server use one definition.
FIELDS = {
    "node_name": {"type": "string", "max_len": 64, "label": "Node name"},
    "gateway_url": {"type": "url", "max_len": 2048, "label": "Gateway URL"},
    "gateway_id": {"type": "id", "label": "Gateway id"},
    "gateway_public_key_hex": {"type": "hex64", "label": "Gateway public key (64 hex)"},
    "ollama_url": {"type": "url", "max_len": 2048, "label": "Ollama URL"},
    "mode": {"type": "choice", "choices": list(node_config.MODES), "label": "Mode"},
    "max_loaded_models": {"type": "int", "min": 0, "max": 2, "label": "Models kept loaded (0-2)"},
    "allowed_models": {"type": "models", "max_items": 64, "label": "Allowed models (empty = built-in catalog)"},
    "allow_pull": {"type": "bool", "label": "Allow the gateway to make Ollama download models"},
    "auto_load": {"type": "bool", "label": "Load an installed model automatically"},
    "max_context_tokens": {"type": "int", "min": 256, "max": 1048576, "label": "Max context tokens"},
    "max_gpu_util_pct": {"type": "number", "min": 1, "max": 100, "label": "Max GPU use %"},
    "max_cpu_util_pct": {"type": "number", "min": 1, "max": 100, "label": "Max CPU use %"},
    "max_temp_c": {"type": "number", "min": 30, "max": 110, "label": "Max GPU temperature °C"},
    "max_ram_util_pct": {"type": "number", "min": 1, "max": 100, "label": "Max RAM use % (100 = no RAM check)"},
    "rate_limit_per_min": {"type": "int", "min": 1, "max": 10000, "label": "Jobs per minute"},
    "max_concurrent_jobs": {"type": "int", "min": 1, "max": 64, "label": "Jobs at the same time"},
}


class EditError(ValueError):
    """The submitted change is invalid. ``str(err)`` is a short message that is safe to show."""


def _check(key, value):
    """Validate one submitted value against FIELDS[key]; return the normalized value or raise EditError."""
    f = FIELDS[key]
    t = f["type"]
    if t in ("string", "url", "id", "hex64", "choice"):
        if not isinstance(value, str):
            raise EditError(f"{key} must be text")
        value = value.strip()
        if any(not c.isprintable() for c in value):
            raise EditError(f"{key} contains control characters")
        if t == "string" and not 1 <= len(value) <= f["max_len"]:
            raise EditError(f"{key} must be 1-{f['max_len']} characters")
        if t == "url" and (len(value) > f["max_len"] or not value.startswith(("http://", "https://"))
                           or any(c.isspace() for c in value)):
            raise EditError(f"{key} must be an http:// or https:// URL")
        if t == "id" and not _ID.match(value):
            raise EditError(f"{key} may use letters, digits and . _ : - (1-128)")
        if t == "hex64":
            if not _HEX64.match(value):
                raise EditError(f"{key} must be 64 hex characters")
            value = value.lower()
        if t == "choice" and value not in f["choices"]:
            raise EditError(f"{key} must be one of {', '.join(f['choices'])}")
        return value
    if t == "bool":
        if not isinstance(value, bool):
            raise EditError(f"{key} must be true or false")
        return value
    if t in ("int", "number"):
        # SECURITY: bool is a subclass of int in Python; refuse it explicitly. Refuse NaN/inf (CWE-1287).
        if isinstance(value, bool) or not isinstance(value, (int, float)):
            raise EditError(f"{key} must be a number")
        if isinstance(value, float) and not math.isfinite(value):
            raise EditError(f"{key} must be a finite number")
        if t == "int":
            if isinstance(value, float):
                if not value.is_integer():
                    raise EditError(f"{key} must be a whole number")
                value = int(value)
        if not f["min"] <= value <= f["max"]:
            raise EditError(f"{key} must be between {f['min']} and {f['max']}")
        return value
    if t == "models":
        if not isinstance(value, list) or len(value) > f["max_items"]:
            raise EditError(f"{key} must be a list of at most {f['max_items']} names")
        out = []
        for name in value:
            if not isinstance(name, str) or not _MODEL_NAME.match(name.strip()):
                raise EditError(f"{key}: model names may use letters, digits and . _ : / -")
            if name.strip() not in out:
                out.append(name.strip())
        return out
    raise EditError("unsupported field")  # pragma: no cover - FIELDS is fixed


def _read_raw(path):
    """Return the current config as a dict ({} when the file does not exist yet)."""
    if not os.path.exists(path):
        return {}
    if os.path.islink(path):
        raise EditError("refusing to write through a symbolic link")
    if os.path.getsize(path) > 1024 * 1024:
        raise EditError("config file is larger than 1 MiB")
    try:
        with open(path, "r", encoding="utf-8") as f:
            raw = json.load(f)
    except (OSError, UnicodeDecodeError, ValueError) as e:
        raise EditError("the current config file cannot be read as JSON; fix or remove it first") from e
    if not isinstance(raw, dict):
        raise EditError("the current config file is not a JSON object")
    return raw


def atomic_write(path, data):
    """Write ``data`` (bytes) to ``path`` atomically, owner-only for new files.

    Security: the temporary file comes from ``mkstemp`` (O_EXCL, mode 0600, unpredictable name) in the same folder,
    is fsynced, then renamed over the target, so readers see the old or the new file, never a partial one
    (CWE-367, CWE-732). A symbolic link at the target is refused (CWE-59).
    """
    folder = os.path.dirname(os.path.abspath(path)) or "."
    if os.path.islink(path):
        raise EditError("refusing to write through a symbolic link")
    fd, tmp = tempfile.mkstemp(prefix=".p2pmanager-", suffix=".tmp", dir=folder)
    try:
        with os.fdopen(fd, "wb") as f:
            f.write(data)
            f.flush()
            os.fsync(f.fileno())
        os.replace(tmp, path)
    except BaseException:
        try:
            os.unlink(tmp)
        except OSError:
            pass
        raise


def update_config(path, changes):
    """Apply ``changes`` (dict of editable keys) to the config at ``path`` and return the changed key names.

    Creates the file (from the node defaults) when it does not exist yet, which is how the first-run setup works.
    Keys not in ``changes`` are kept exactly as they were, including keys this manager does not know.

    Raises:
        EditError: unknown key, bad value, or a result the node itself would refuse.
    """
    if not isinstance(changes, dict) or not changes:
        raise EditError("nothing to change")
    unknown = [k for k in changes if k not in FIELDS]
    if unknown:
        # SECURITY: no mass assignment; file paths and other keys cannot be set from the browser (CWE-915).
        raise EditError("these settings cannot be changed here: " + ", ".join(sorted(str(k)[:40] for k in unknown)))
    clean = {k: _check(k, v) for k, v in changes.items()}
    raw = _read_raw(path)
    if not raw:
        # Nested blocks are left out: the node fills in their defaults itself, so a new file does not pin them.
        raw = {k: v for k, v in node_config.DEFAULTS.items() if k not in ("tls", "hardware", "self_training")}
    raw.update(clean)
    text = json.dumps(raw, indent=2) + "\n"
    try:
        # SECURITY: the node's own validator has the last word (same rules as the daemon, gui-roadmap).
        node_config.parse(text)
    except (node_config.ConfigError, TypeError, ValueError) as e:
        raise EditError("the node would refuse this config: " + str(e)[:160]) from e
    atomic_write(path, text.encode("utf-8"))
    return sorted(clean)


def set_enroll_token(config_path, token):
    """Save the gateway enrollment token next to the config and point ``enroll_token_file`` at it.

    Returns the token file name (never the token). Raises EditError for an invalid token or config.
    Security: same rule as the node (16-512 visible ASCII, which also blocks header injection, CWE-113); the token
    goes only into its own owner-only file (CWE-798, CWE-522).
    """
    if not isinstance(token, str):
        raise EditError("token must be text")
    tok = token.strip()
    if not 16 <= len(tok) <= 512 or any(not 0x21 <= ord(c) <= 0x7E for c in tok):
        raise EditError("the token must be 16-512 visible characters without spaces")
    raw = _read_raw(config_path)
    if not raw:
        raise EditError("save the node settings first, then add the token")
    current = raw.get("enroll_token_file") or ""
    if not isinstance(current, str):
        raise EditError("enroll_token_file in the config must be text")
    folder = os.path.dirname(os.path.abspath(config_path))
    if current:
        target = current if os.path.isabs(current) else os.path.join(folder, current)
    else:
        target = os.path.join(folder, TOKEN_FILE_NAME)
    atomic_write(target, (tok + "\n").encode("ascii"))
    if not current:
        raw["enroll_token_file"] = TOKEN_FILE_NAME
        atomic_write(config_path, (json.dumps(raw, indent=2) + "\n").encode("utf-8"))
    return os.path.basename(target)


def schema():
    """Return the editable-field definitions for the dashboard form, each with the node's default value.

    The default pre-fills the form on first run, when no node.json exists yet.
    """
    return [{"key": k, "default": node_config.DEFAULTS.get(k), **v} for k, v in FIELDS.items()]
