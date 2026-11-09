"""Model disk quota for ``load_model`` pulls (NODE-SPEC section 4.1; shared vectors ``pull_quota``).

Purpose: with ``allow_pull`` a signed ``load_model`` for a model that is not installed makes the node's Ollama download
it. Without a bound, a gateway (or anyone who holds its signing key) could fill the provider's disk. Config
``max_model_disk_gb`` sets how much disk the installed models may use; this module decides, step by step, whether a
pull may start, go on, and be kept.

Inputs / trust boundaries: the operator's config (trusted), the node's own Ollama ``/api/tags`` sizes and the
``/api/pull`` progress objects (the provider's own backend; every field is type-checked before use).
Outputs: a verdict string ("" = go on) that node.py maps to a command result.

Security controls:
  - CWE-400 / CWE-770: a pull is refused when no quota is set (deny by default), when the installed models already
    fill the quota, and it is stopped as soon as its announced layer sizes would cross the quota; the result is checked
    again against ``/api/tags`` after the pull.
  - CWE-1284 / CWE-20: only a string ``digest`` with a numeric, non-boolean ``total >= 0`` counts; totals are floored
    and capped at 2^51 so a hostile value cannot overflow the sum in any of the five node languages; at most 64
    layers per pull.

Dependencies: Python standard library only (math).
"""
import math

GIB = 1 << 30
MAX_QUOTA_GB = 1048576  # config upper bound (2^50 bytes)
TOTAL_CAP = 1 << 51  # above every quota, small enough that 64 of them still fit in int64
MAX_LAYERS = 64

UNSET, EXCEEDED, FAILED = "disk_quota_unset", "disk_quota_exceeded", "pull_failed"
# Verdict -> (command result code, message) as NODE-SPEC section 4.1 lists them.
RESULTS = {UNSET: ("permission_denied", UNSET), EXCEEDED: ("resource_exhausted", EXCEEDED), FAILED: ("internal", "pull failed")}


def _is_num(v):
    """True for a JSON number; bool is an int subclass in Python and must not count (CWE-1287)."""
    return isinstance(v, (int, float)) and not isinstance(v, bool)


def quota_bytes(gb):
    """floor(max_model_disk_gb * 2^30) for a validated, non-negative config value."""
    return int(math.floor(gb * GIB))


def used_bytes(tags):
    """Sum of the installed models' sizes; a missing, negative or non-numeric size counts 0."""
    total = 0
    for t in tags:
        s = t.get("size") if isinstance(t, dict) else None
        if _is_num(s) and s > 0:
            total += TOTAL_CAP if s > TOTAL_CAP else int(s)
    return total


class PullQuota:
    """The quota steps for one pull: start(), feed() per progress object, finish() after the stream.

    :param quota: quota in bytes (0 = no quota set). :param used: bytes the installed models use before the pull.
    Every method returns "" to go on or a verdict (``disk_quota_unset``, ``disk_quota_exceeded``, ``pull_failed``).
    """

    def __init__(self, quota, used):
        self.quota, self.used = quota, used
        self.layers = {}
        self.success = False

    def start(self):
        # SECURITY: deny by default; a pull needs an explicit quota (CWE-770).
        if self.quota <= 0:
            return UNSET
        if self.used >= self.quota:
            return EXCEEDED
        return ""

    def feed(self, ev):
        if not isinstance(ev, dict):
            return ""
        if ev.get("error") is not None:
            return FAILED
        if ev.get("status") == "success":
            self.success = True
        d, t = ev.get("digest"), ev.get("total")
        if isinstance(d, str) and _is_num(t) and t >= 0:
            t = TOTAL_CAP if t > TOTAL_CAP else int(math.floor(t))
            if d not in self.layers:
                # SECURITY: a bounded layer table (CWE-770).
                if len(self.layers) >= MAX_LAYERS:
                    return FAILED
                self.layers[d] = 0
            self.layers[d] = max(self.layers[d], t)
            # SECURITY: stop the download before it can cross the quota (CWE-400).
            if self.used + sum(self.layers.values()) > self.quota:
                return EXCEEDED
        return ""

    def finish(self, used_after):
        if not self.success:
            return FAILED
        if used_after > self.quota:
            return EXCEEDED
        return ""
