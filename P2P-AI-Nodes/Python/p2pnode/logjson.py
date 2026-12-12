"""Opt-in JSON structured logs for the Python node (PRC-B-17).

Purpose: with --log-json (or P2P_NODE_LOG_JSON=1) every logging record is written to stderr as one JSON object per
line: {"ts": RFC 3339 UTC, "level": "info|warn|error|debug", "msg": "..."}. Off by default so existing log parsers
keep working. Same flag/env name and field names as the Go node (cmd/p2pnode/logjson.go).
Trust boundary: log messages may embed peer-influenced strings.
SECURITY: json.dumps(ensure_ascii=True) escapes quotes, backslashes, every control character (incl. CR/LF) and
U+2028/2029, so one record is always exactly one line (CWE-117, NIST AU-3). Tracebacks and exception arguments are
NOT emitted (CWE-532): only the already-formatted message is. No new fields carry secrets; messages are unchanged.
Dependencies: standard library only.
"""
import json
import logging
import os
import sys
import time

_LEVELS = {"DEBUG": "debug", "INFO": "info", "WARNING": "warn", "ERROR": "error", "CRITICAL": "error"}


class JsonFormatter(logging.Formatter):
    """Formats a record as a single-line JSON object (see module docstring)."""

    def format(self, record):
        # SECURITY: getMessage() only; exc_info/stack_info are dropped on purpose (CWE-532: may hold secrets).
        t = time.strftime("%Y-%m-%dT%H:%M:%S", time.gmtime(record.created)) + ".%03dZ" % (record.msecs % 1000)
        return json.dumps(
            {"ts": t, "level": _LEVELS.get(record.levelname, "info"), "msg": record.getMessage()},
            ensure_ascii=True,  # SECURITY: escapes control chars and non-ASCII line separators (CWE-117)
            separators=(",", ":"),
        )


def wanted(flag_on):
    """True for --log-json or an env value of exactly "1" (allow-list; nothing else enables it)."""
    return bool(flag_on) or os.environ.get("P2P_NODE_LOG_JSON") == "1"


def configure(json_logs, stream=None):
    """Install the root handler: JSON when json_logs, else the legacy text format. Level INFO."""
    h = logging.StreamHandler(stream or sys.stderr)
    h.setFormatter(JsonFormatter() if json_logs else logging.Formatter("%(asctime)s %(levelname)s %(message)s"))
    root = logging.getLogger()
    root.handlers[:] = [h]
    root.setLevel(logging.INFO)
