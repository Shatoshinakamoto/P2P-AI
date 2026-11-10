"""Admin audit trail and hourly usage history (the same routes and JSON as the Go gateway's admin_observe.go).

Routes (admin only): GET /v1/admin/audit, GET /v1/admin/usage/history?hours=1..168.

Trust boundary: every request to an admin path (method, path, client address, key id, status).

Security controls:
  * Every non-GET request to an admin path and every 401/403 on one is recorded, so a changed setting or a guessing
    attempt leaves a record (NIST AU-2, AU-3, AU-12; CWE-778). The trail holds method, path, key id, address and status
    only: never bodies, key secrets or tokens (CWE-532).
  * Two bounded rings (500 changes, 200 refusals) so a flood of refused requests cannot push out real changes (CWE-770).
  * Usage history keeps counters only, in memory, 7 days of hourly buckets, 64 keys per bucket (CWE-770).
  * Admin source allow-list (GATEWAY_ADMIN_ALLOW_CIDRS): admin API paths answer 403 to any other TCP peer address before the
    key is checked (NIST AC-3(7), SC-7; CWE-284). It narrows access and never widens it.
  * Opt-in persistence (GATEWAY_ADMIN_HISTORY_FILE): owner-only file written atomically, read with a size cap, events past
    GATEWAY_ADMIN_HISTORY_DAYS dropped, a damaged file ignored (NIST AU-4, AU-11; CWE-732, CWE-770).
Limits: per process; without the file, lost on restart. Ship the access log for long-term records.
"""
from __future__ import annotations

import ipaddress
import json
import logging
import os
import threading
import time
from typing import Any, Dict, List

AUDIT_CHANGES_MAX = 500
AUDIT_DENIED_MAX = 200
AUDIT_PATH_MAX = 120  # the path of a refused request is client text
USAGE_HOURS = 168
USAGE_KEYS_PER_HOUR = 64


def is_admin_path(path: str) -> bool:
    """Admin-only API paths, as in the Go gateway's isAdminPath (the toolkit route does not exist here)."""
    return path == "/v1/status" or path == "/v1/admin" or path.startswith("/v1/admin/") or path == "/api/pull"


class AuditLog:
    def __init__(self) -> None:
        self._lock = threading.Lock()
        self._changes: List[Dict[str, Any]] = []
        self._denied: List[Dict[str, Any]] = []
        self.dirty = False

    def record(self, method: str, path: str, ip: str, key_id: str, status: int) -> None:
        """Note the result of one request when it touched an admin path (a change, or a 401/403 refusal)."""
        if not is_admin_path(path):
            return
        if status in (401, 403):
            kind = "denied"
        elif method not in ("GET", "HEAD", "OPTIONS"):
            kind = "change"
        else:
            return
        ev = {"at": int(time.time()), "kind": kind, "method": method, "path": path[:AUDIT_PATH_MAX], "key_id": key_id,
              "ip": ip, "status": status}
        self.dirty = True
        with self._lock:
            ring, cap = (self._denied, AUDIT_DENIED_MAX) if kind == "denied" else (self._changes, AUDIT_CHANGES_MAX)
            ring.append(ev)
            del ring[:-cap]

    def view(self, n: int = 300) -> List[Dict[str, Any]]:
        with self._lock:
            allev = self._changes + self._denied
        allev.sort(key=lambda e: e["at"], reverse=True)
        return allev[:n]


class UsageHistory:
    def __init__(self) -> None:
        self._lock = threading.Lock()
        self._buckets: Dict[int, Dict[str, Any]] = {}
        self.dirty = False

    def add(self, key_id: str, tokens: int) -> None:
        hour = int(time.time()) // 3600 * 3600
        self.dirty = True
        with self._lock:
            b = self._buckets.get(hour)
            if b is None:
                b = self._buckets[hour] = {"tokens": 0, "requests": 0, "by_key": {}}
                for t in [t for t in self._buckets if t < hour - USAGE_HOURS * 3600]:
                    del self._buckets[t]
            b["tokens"] += tokens
            b["requests"] += 1
            if key_id not in b["by_key"] and len(b["by_key"]) >= USAGE_KEYS_PER_HOUR:
                key_id = "other"
            b["by_key"][key_id] = b["by_key"].get(key_id, 0) + tokens

    def view(self, hours: int = USAGE_HOURS) -> Dict[str, Any]:
        if hours < 1 or hours > USAGE_HOURS:
            hours = USAGE_HOURS
        now = int(time.time()) // 3600 * 3600
        rows: List[Dict[str, int]] = []
        per_key: Dict[str, int] = {}
        with self._lock:
            for i in range(hours - 1, -1, -1):
                t = now - i * 3600
                b = self._buckets.get(t)
                rows.append({"start": t, "tokens": b["tokens"] if b else 0, "requests": b["requests"] if b else 0})
                if b:
                    for k, v in b["by_key"].items():
                        per_key[k] = per_key.get(k, 0) + v
        top = sorted(({"key_id": k, "tokens": v} for k, v in per_key.items()), key=lambda x: -x["tokens"])[:10]
        return {"bucket_s": 3600, "buckets": rows, "top_keys": top, "replica_only": True}


ADMIN_ALLOW_MAX = 32
HISTORY_MAX_BYTES = 8 << 20
_log = logging.getLogger("p2p-gateway")


def parse_admin_allow(entries: List[str]) -> list:
    """GATEWAY_ADMIN_ALLOW_CIDRS entries (CIDR blocks or single addresses) as networks; raises ConfigError."""
    from .config import ConfigError

    if len(entries) > ADMIN_ALLOW_MAX:
        raise ConfigError("GATEWAY_ADMIN_ALLOW_CIDRS lists at most 32 entries")
    out = []
    for e in entries:
        if "%" in e:
            raise ConfigError("GATEWAY_ADMIN_ALLOW_CIDRS must list CIDR blocks or IP addresses")
        try:
            out.append(ipaddress.ip_network(e, strict=False))
        except ValueError:
            raise ConfigError("GATEWAY_ADMIN_ALLOW_CIDRS must list CIDR blocks or IP addresses") from None
    return out


def admin_source_allowed(networks: list, ip: str) -> bool:
    """True when no list is set or ip is in it. An address that does not parse is refused when a list is set."""
    if not networks:
        return True
    try:
        a = ipaddress.ip_address(ip)
    except ValueError:
        return False
    if isinstance(a, ipaddress.IPv6Address) and a.ipv4_mapped is not None:
        a = a.ipv4_mapped
    return any(a.version == n.version and a in n for n in networks)


def save_history(path: str, audit: AuditLog, usage: UsageHistory, days: int) -> None:
    """Write the trail and the history atomically and owner-only (only when something changed)."""
    if not path or not (audit.dirty or usage.dirty):
        return
    audit.dirty = usage.dirty = False
    oldest = int(time.time()) - days * 86400
    with audit._lock:  # noqa: SLF001
        changes = [e for e in audit._changes if e["at"] >= oldest]
        denied = [e for e in audit._denied if e["at"] >= oldest]
    with usage._lock:  # noqa: SLF001
        buckets = {str(t): b for t, b in usage._buckets.items()}
    tmp = path + ".tmp"
    try:
        fd = os.open(tmp, os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600)  # SECURITY: owner-only (CWE-732)
        with os.fdopen(fd, "w") as f:
            json.dump({"version": 1, "changes": changes, "denied": denied, "usage": buckets}, f)
        os.replace(tmp, path)
    except OSError as e:
        audit.dirty = True  # retry on the next tick
        _log.warning("saving GATEWAY_ADMIN_HISTORY_FILE failed (%s); retrying", e)


def load_history(path: str, audit: AuditLog, usage: UsageHistory, days: int) -> None:
    """Restore the trail and the history; problems are logged and the gateway starts with empty history."""
    if not path or not os.path.exists(path):
        return
    try:
        if os.path.getsize(path) > HISTORY_MAX_BYTES:
            _log.warning("GATEWAY_ADMIN_HISTORY_FILE is larger than %d bytes; ignoring it", HISTORY_MAX_BYTES)
            return
        with open(path) as f:
            data = json.load(f)
        if data.get("version") != 1:
            raise ValueError("version")
        now = int(time.time())
        oldest = now - days * 86400

        def keep(events: Any, cap: int) -> List[Dict[str, Any]]:
            out = []
            for e in events if isinstance(events, list) else []:
                if isinstance(e, dict) and isinstance(e.get("at"), int) and oldest <= e["at"] <= now + 60:
                    out.append({"at": e["at"], "kind": str(e.get("kind", ""))[:16], "method": str(e.get("method", ""))[:16],
                                "path": str(e.get("path", ""))[:AUDIT_PATH_MAX], "key_id": str(e.get("key_id", ""))[:64],
                                "ip": str(e.get("ip", ""))[:64], "status": int(e.get("status", 0))})
            return out[-cap:]

        with audit._lock:  # noqa: SLF001
            audit._changes = keep(data.get("changes"), AUDIT_CHANGES_MAX)
            audit._denied = keep(data.get("denied"), AUDIT_DENIED_MAX)
        with usage._lock:  # noqa: SLF001
            for t, b in (data.get("usage") or {}).items():
                t = int(t)
                if t % 3600 == 0 and now - USAGE_HOURS * 3600 <= t <= now and len(b["by_key"]) <= USAGE_KEYS_PER_HOUR + 1:
                    usage._buckets[t] = {"tokens": int(b["tokens"]), "requests": int(b["requests"]),
                                         "by_key": {str(k)[:64]: int(v) for k, v in b["by_key"].items()}}
    except (OSError, ValueError, KeyError, TypeError, AttributeError):
        _log.warning("GATEWAY_ADMIN_HISTORY_FILE is not valid; starting with empty admin history")
