"""logsetup.py: log format and the per-request access log line (docs/features/gateway-structured-logs.md).

Inputs: GATEWAY_LOG_FORMAT (text|json) from Config. Trust boundary: log fields come from the gateway and from
request metadata (method, path, client id), never from bodies, credentials or query strings.
Security: CWE-117 log injection (JSON escaping; client ids must match ID_RE), CWE-532 secrets in logs (only the
key id is logged, never the key), NIST AU-3 / AU-12 (who, what, when, outcome).
"""
from __future__ import annotations

import json
import logging
import re
import secrets
import time

# A client's X-Request-Id is kept only when it is short and made of safe characters (CWE-117).
ID_RE = re.compile(r"^[A-Za-z0-9._:-]{1,64}$")


def new_request_id() -> str:
    """Gateway-generated id, req- plus 16 hex characters from a CSPRNG (never taken from the client)."""
    return "req-" + secrets.token_hex(8)


class JsonFormatter(logging.Formatter):
    """One JSON object per line. The access line's fields are merged into the object; free-text messages
    (node attach, errors) become {"time","level","msg"}. json.dumps escapes control characters (CWE-117)."""

    def format(self, record: logging.LogRecord) -> str:
        obj = {"time": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime(record.created)),
               "level": record.levelname, "msg": record.getMessage()}
        access = getattr(record, "access", None)
        if access:
            obj.update(access)
        if record.exc_info:
            obj["error"] = record.exc_info[0].__name__ if record.exc_info[0] else "error"  # no stack in JSON lines
        return json.dumps(obj, separators=(",", ":"), ensure_ascii=True)


def setup_logging(fmt: str) -> None:
    """Configure the root logger: 'json' for one JSON object per line, 'text' for the familiar format."""
    handler = logging.StreamHandler()
    if fmt == "json":
        handler.setFormatter(JsonFormatter())
    else:
        handler.setFormatter(logging.Formatter("%(asctime)s %(levelname)s %(name)s %(message)s"))
    root = logging.getLogger()
    root.handlers[:] = [handler]
    root.setLevel(logging.INFO)
