"""Admin audit trail and hourly usage history (the same routes and JSON as the Go gateway's admin_observe.go).

Routes (admin only): GET /v1/admin/audit, GET /v1/admin/usage/history?hours=1..168.

Trust boundary: every request to an admin path (method, path, client address, key id, status).

Security controls:
  * Every non-GET request to an admin path and every 401/403 on one is recorded, so a changed setting or a guessing
    attempt leaves a record (NIST AU-2, AU-3, AU-12; CWE-778). The trail holds method, path, key id, address and status
    only: never bodies, key secrets or tokens (CWE-532).
  * Two bounded rings (500 changes, 200 refusals) so a flood of refused requests cannot push out real changes (CWE-770).
  * Usage history keeps counters only, in memory, 7 days of hourly buckets, 64 keys per bucket (CWE-770).
Limits: per process and in memory; lost on restart. Ship the access log for long-term records.
"""
from __future__ import annotations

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

    def add(self, key_id: str, tokens: int) -> None:
        hour = int(time.time()) // 3600 * 3600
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
