"""Activity list of the node (NODE-SPEC section 9.1): the last commands the gateway sent and how each ended.

The volunteer's desktop app reads it through the loopback status server (``GET /activity?limit=N``, 1 to 500, default
100, newest first) to show what the node is doing. This is the Python port of the Go node's ``activity.go``; both run
the shared cases in ``spec/vectors.json`` ``activity``.

What it keeps, per command: arrival time (unix seconds), the command type, and only metadata: the workspace id for
``workspace_*`` and ``archive_*``, the tool name and its ``path`` argument for ``workspace_tool``, the model name for
``load_model``; then the outcome (``ok``, ``refused``, ``failed``, ``forwarded``), the error code when not ok, and the
milliseconds from arrival to result.

Inputs / trust boundaries: commands are signed by the trusted gateway, but tool paths and model names were written by a
model or a gateway operator, so they are treated as untrusted text. Output: plain dicts the status server encodes as
JSON for a loopback-only listener.

Security controls:
* Metadata only: never a prompt, an answer, file contents, a key, a token, an error message or any other argument
  (CWE-200, CWE-532).
* Every kept string is cut to a fixed number of code points and stripped of control (Cc) and format (Cf) characters,
  so a crafted path cannot forge lines or reorder text in a viewer (CWE-117).
* Bounded memory: a ring of 500 entries and at most 256 commands waiting for a result; the oldest waiting one is
  recorded as ``forwarded`` when more arrive (CWE-400, CWE-770). Command ids used as keys are cut to 128 code points.
* One lock, no I/O under it (CWE-362).

Dependencies: Python standard library only (``unicodedata`` for the character classes).
"""
import re
import threading
import time
import unicodedata
from urllib.parse import parse_qs

CAP = 500        # entries kept; GET /activity never returns more
WAIT = 256       # commands waiting for their result at once
PATH_CAP = 256   # longest kept path; shorter caps for the other fields below
DEFAULT_LIMIT = 100
# An optional sign and 1 to 18 ASCII digits (re.ASCII keeps \d from matching other digit characters).
_LIMIT_RE = re.compile(r"[+-]?[0-9]{1,18}")

# Error codes that mean the node tried and something broke; every other failure is the node saying no.
_FAILED = frozenset(("internal", "unavailable", "deadline_exceeded"))


def clean_text(s, n):
    """Return at most ``n`` code points of ``s`` without control (Cc) or format (Cf) characters.

    Args:
        s: any value; a non-string is treated as empty (the command body is untrusted JSON).
        n: the most code points to keep (removed characters do not count).
    Returns:
        str: the cleaned, cut text.
    Security: CWE-117 (no line breaks, escapes or bidi controls reach a log or viewer), CWE-400 (bounded length).
    """
    if not isinstance(s, str) or n <= 0:
        return ""
    out = []
    for ch in s:
        if len(out) >= n:
            break
        # SECURITY: drop C0/C1 controls (Cc) and format characters such as U+202E or U+200B (Cf) (CWE-117), and lone
        # surrogates (Cs, from a malformed JSON escape) that could not be encoded in the answer.
        if unicodedata.category(ch) in ("Cc", "Cf", "Cs"):
            continue
        out.append(ch)
    return "".join(out)


def outcome_of(ok, code):
    """Sort a command result into ``(outcome, kept_code)``.

    ``ok`` -> ("ok", ""); codes internal, unavailable, deadline_exceeded -> "failed" (the node tried); any other code
    -> "refused" (policy, limits, bad input). The code is cleaned and cut to 40 code points (CWE-117).
    """
    if ok:
        return "ok", ""
    code = clean_text(code if isinstance(code, str) else "", 40)
    return ("failed" if code in _FAILED else "refused"), code


def _str(d, key):
    """``d[key]`` when ``d`` is a dict and the value is a string, else ``""`` (untrusted JSON, CWE-20)."""
    if isinstance(d, dict):
        v = d.get(key)
        if isinstance(v, str):
            return v
    return ""


def _sub(d, key):
    """``d[key]`` when it is a dict, else an empty dict."""
    if isinstance(d, dict) and isinstance(d.get(key), dict):
        return d[key]
    return {}


def _entry(ctype, body):
    """The metadata kept for a command of type ``ctype`` with body ``body`` (NODE-SPEC 9.1). Metadata only (CWE-200)."""
    ctype = ctype if isinstance(ctype, str) else ""
    e = {"command": clean_text(ctype, 40)}
    if ctype.startswith(("workspace_", "archive_")):
        ws = clean_text(_str(body, "workspace_id"), 80)
        if ws:
            e["workspace"] = ws
    if ctype == "workspace_tool":
        tool = clean_text(_str(body, "tool"), 64)
        if tool:
            e["tool"] = tool
        # SECURITY: only the path argument, never contents or any other argument (CWE-200).
        path = clean_text(_str(_sub(body, "arguments"), "path"), PATH_CAP)
        if path:
            e["path"] = path
    elif ctype == "load_model":
        model = clean_text(_str(_sub(body, "model"), "name"), 120)
        if model:
            e["model"] = model
    return e


class Activity:
    """Fixed-size ring of command entries; thread-safe.

    Use ``begin`` when a verified command arrives, ``end`` when its result is sent, ``settle`` when it was handed to a
    runner that answers itself, and ``refused`` for an envelope that failed verification. ``list`` serves the route.
    """

    def __init__(self, now=time.time):
        self._lock = threading.Lock()
        self._ring = []           # newest last; at most CAP entries
        self._total = 0           # entries recorded since start
        self._seq = 0
        self._pending = {}        # command id -> (entry, start_monotonic, seq)
        self._now = now
        self._mono = time.monotonic

    def _add_locked(self, e):
        self._ring.append(e)
        if len(self._ring) > CAP:
            del self._ring[0]     # SECURITY: bounded ring (CWE-400)
        self._total += 1

    def begin(self, cid, ctype, body):
        """Record that command ``cid`` of type ``ctype`` arrived. Ignored without an id."""
        cid = clean_text(cid, 128)  # SECURITY: bounded key (CWE-400)
        if not cid:
            return
        e = _entry(ctype, body)
        with self._lock:
            e["time"] = int(self._now())
            if len(self._pending) >= WAIT:
                # The oldest waiting command never got a result here (forwarded or lost): record it as such.
                old = min(self._pending, key=lambda k: self._pending[k][2])
                oe, _, _ = self._pending.pop(old)
                oe["outcome"] = "forwarded"
                oe["ms"] = 0
                self._add_locked(oe)
            self._seq += 1
            self._pending[cid] = (e, self._mono(), self._seq)

    def end(self, cid, ok, code):
        """Record the result of command ``cid``; a result for a command ``begin`` never saw is ignored."""
        cid = clean_text(cid, 128)
        with self._lock:
            p = self._pending.pop(cid, None)
            if p is None:
                return
            e, start, _ = p
            e["ms"] = int((self._mono() - start) * 1000)
            e["outcome"], c = outcome_of(ok, code)
            if c:
                e["code"] = c
            self._add_locked(e)

    def settle(self, cid):
        """Record command ``cid`` as ``forwarded`` if it is still waiting (a runner sends its result itself)."""
        cid = clean_text(cid, 128)
        with self._lock:
            p = self._pending.pop(cid, None)
            if p is None:
                return
            e, start, _ = p
            e["ms"] = int((self._mono() - start) * 1000)
            e["outcome"] = "forwarded"
            self._add_locked(e)

    def refused(self, ctype, code):
        """Record a command that ended before any handler, such as an envelope that failed verification."""
        e = {"command": clean_text(ctype, 40), "outcome": "refused", "ms": 0}
        c = clean_text(code, 40)
        if c:
            e["code"] = c
        with self._lock:
            e["time"] = int(self._now())
            self._add_locked(e)

    def list(self, limit):
        """Return ``(entries, total)``: at most ``limit`` entries newest first (copies), and the count since start.

        A ``limit`` outside 1..500 means 100 (CWE-20, CWE-400).
        """
        if not isinstance(limit, int) or isinstance(limit, bool) or limit < 1 or limit > CAP:
            limit = DEFAULT_LIMIT
        with self._lock:
            out = [dict(e) for e in reversed(self._ring[-limit:])]
            return out, self._total


def parse_limit(query, default=None):
    """The ``limit`` of a ``GET /activity`` query string (``"limit=10"``), parsed like the Go node's ``strconv.Atoi``:
    an optional sign and ASCII digits, nothing else (no spaces); anything unusable means ``default`` (``DEFAULT_LIMIT``
    when None). ``GET /changes`` uses the same rule with its own default; the caller still checks the range.

    Security: parsed as base 10, never evaluated; at most 18 digits, which is out of range anyway (CWE-20, CWE-400).
    """
    vals = parse_qs(query or "", keep_blank_values=True).get("limit")
    if not vals or not _LIMIT_RE.fullmatch(vals[0]):
        return DEFAULT_LIMIT if default is None else default
    return int(vals[0])
