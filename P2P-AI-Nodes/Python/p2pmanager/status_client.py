"""Read-only client for a node's loopback status server (NODE-SPEC section 9).

Inputs: a ``host:port`` address (normally the node config's ``status_listen``). Outputs: a sanitized dict that the
dashboard can render. Trust boundary: the HTTP response comes from a local process. It is usually our own node, but
any local program could be listening on that port, so every byte is treated as untrusted data.

Security controls:
- Loopback only: the address must be a literal loopback IP or ``localhost``; anything else is refused before a
  socket is opened, so the manager can never be pointed at a remote host (SSRF, CWE-918; CWE-668).
- ``http.client`` is used directly, so redirects are never followed (CWE-601 / SSRF via redirect).
- Hard caps: 2 s timeout and 256 KiB body limit (resource exhaustion, CWE-400).
- Allow-list sanitizer: only known fields with the expected types are kept, strings are length-capped and
  stripped of control characters, lists are capped (CWE-20, ASVS V5.1). The dashboard also renders with
  ``textContent`` only, so a hostile value cannot become markup (CWE-79).
- Errors are reported as short fixed strings, never raw exception text (CWE-209).

Dependencies: standard library only (``http.client``, ``json``, ``ipaddress``).
"""
import http.client
import ipaddress
import json

TIMEOUT_S = 2.0
MAX_BODY = 256 * 1024
MAX_STR = 200
MAX_LIST = 32


class StatusError(Exception):
    """A status fetch failed. ``str(err)`` is a short, fixed, user-safe message."""


def parse_loopback(addr, allow_port_zero=False):
    """Split and validate a loopback ``host:port`` address.

    Args:
        addr (str): ``"127.0.0.1:8081"``, ``"localhost:8081"`` or ``"[::1]:8081"``.
        allow_port_zero (bool): accept port 0 ("pick a free port"); only meaningful for a listen address.
    Returns:
        tuple[str, int]: host (without brackets) and port 1-65535 (or 0 when allowed).
    Raises:
        ValueError: the address is empty, malformed, or not loopback.
    Security: refuses every non-loopback host so neither a config file nor a CLI flag can turn the manager into a
    network client for other hosts (CWE-918). ``localhost`` is accepted because the node daemons accept it.
    """
    if not isinstance(addr, str) or not addr or len(addr) > 64:
        raise ValueError("address must be host:port")
    if addr.startswith("["):  # [::1]:port
        host, sep, port = addr[1:].partition("]:")
    else:
        host, sep, port = addr.rpartition(":")
    if not sep or not (port.isascii() and port.isdigit()) or len(port) > 5:
        raise ValueError("address must be host:port")
    p = int(port)
    if not (0 if allow_port_zero else 1) <= p <= 65535:
        raise ValueError("port out of range")
    if host != "localhost":
        try:
            ip = ipaddress.ip_address(host)
        except ValueError as e:
            raise ValueError("host must be a loopback address") from e
        # SECURITY: only loopback; a DNS name other than "localhost" is refused so it cannot resolve elsewhere.
        if not ip.is_loopback:
            raise ValueError("host must be a loopback address")
    return host, p


def _clean_str(v):
    """Return ``v`` as a printable string of at most MAX_STR characters, or None if it is not a string."""
    if not isinstance(v, str):
        return None
    # SECURITY: drop control characters (terminal/log injection, CWE-117) and cap length (CWE-400).
    return "".join(c for c in v if c.isprintable())[:MAX_STR]


def _num(v):
    """Return ``v`` if it is a finite int/float (not bool), else None."""
    if isinstance(v, bool) or not isinstance(v, (int, float)):
        return None
    if isinstance(v, float) and v != v:  # NaN
        return None
    return v


def sanitize_status(raw):
    """Keep only the documented ``/status`` fields, with checked types.

    Args:
        raw (object): parsed JSON from ``GET /status``.
    Returns:
        dict: ``peer_id, mode, registered, version, loaded[], active_jobs, counters{}, hardware{}`` (missing or
        malformed fields come back as None / empty).
    Security: allow-list projection (ASVS V5.1.3); unknown keys are dropped so an unexpected field such as a key
    or token can never reach the browser even if a node implementation leaked one (CWE-200).
    """
    if not isinstance(raw, dict):
        raise StatusError("status is not a JSON object")
    out = {
        "peer_id": _clean_str(raw.get("peer_id")),
        "mode": _clean_str(raw.get("mode")),
        "registered": raw.get("registered") if isinstance(raw.get("registered"), bool) else None,
        "version": _clean_str(raw.get("version")),
        "active_jobs": _num(raw.get("active_jobs")),
        "loaded": [],
        "counters": {},
        # gpu_count: Python/TypeScript/Go nodes send a gpus list; Rust and C++ send only the number of GPUs.
        "hardware": {"cpu_cores": None, "ram_gb": None, "gpu_count": None, "gpus": []},
    }
    loaded = raw.get("loaded")
    if isinstance(loaded, list):
        for m in loaded[:MAX_LIST]:
            # Some nodes send names, others objects with a name field.
            name = _clean_str(m.get("name") if isinstance(m, dict) else m)
            if name:
                out["loaded"].append(name)
    counters = raw.get("counters")
    if isinstance(counters, dict):
        for k, v in list(counters.items())[:MAX_LIST]:
            key, val = _clean_str(k), _num(v)
            if key and val is not None:
                out["counters"][key[:64]] = val
    hw = raw.get("hardware")
    if isinstance(hw, dict):
        out["hardware"]["cpu_cores"] = _num(hw.get("cpu_cores"))
        out["hardware"]["ram_gb"] = _num(hw.get("ram_gb"))
        gpus = hw.get("gpus")
        count = _num(gpus)
        if count is not None and count >= 0:
            out["hardware"]["gpu_count"] = int(count)
        if isinstance(gpus, list):
            out["hardware"]["gpu_count"] = len(gpus)
            for g in gpus[:MAX_LIST]:
                if isinstance(g, dict):
                    out["hardware"]["gpus"].append({
                        "vendor": _clean_str(g.get("vendor")),
                        "model": _clean_str(g.get("model")),
                        "vram_gb": _num(g.get("vram_gb")),
                    })
    return out


def _get_json(host, port, path):
    """GET ``path`` from the loopback server and parse a JSON body (capped, no redirects).

    Raises StatusError with a fixed message on any failure.
    """
    conn = http.client.HTTPConnection(host, port, timeout=TIMEOUT_S)
    try:
        conn.request("GET", path, headers={"Accept": "application/json"})
        resp = conn.getresponse()
        if resp.status != 200:
            raise StatusError(f"node answered HTTP {int(resp.status)}")
        # SECURITY: read at most MAX_BODY + 1 bytes so an oversized body is detected without buffering it (CWE-400).
        body = resp.read(MAX_BODY + 1)
        if len(body) > MAX_BODY:
            raise StatusError("status response too large")
        try:
            return json.loads(body.decode("utf-8"))
        except (UnicodeDecodeError, json.JSONDecodeError) as e:
            raise StatusError("status response is not JSON") from e
    except StatusError:
        raise
    except (OSError, http.client.HTTPException) as e:
        # SECURITY: fixed message; the exception text (paths, addresses) is not shown to the user (CWE-209).
        raise StatusError("node status server is not reachable") from e
    finally:
        conn.close()


def fetch(addr):
    """Fetch health and status from the node at ``addr`` and return a dashboard snapshot.

    Args:
        addr (str): loopback ``host:port`` (validated by parse_loopback).
    Returns:
        dict: ``{"reachable": bool, "healthy": bool, "error": str|None, "status": dict|None}``. Never raises for
        network problems; they become ``reachable: False`` with a fixed error string.
    Raises:
        ValueError: ``addr`` is not a loopback address (a configuration error, reported at startup).
    """
    host, port = parse_loopback(addr)
    try:
        health = _get_json(host, port, "/healthz")
        healthy = isinstance(health, dict) and health.get("ok") is True
        status = sanitize_status(_get_json(host, port, "/status"))
    except StatusError as e:
        return {"reachable": False, "healthy": False, "error": str(e), "status": None}
    return {"reachable": True, "healthy": healthy, "error": None, "status": status}
