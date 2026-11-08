"""Validation and bounds for client generation options (parity with the Go gateway's options.go).

Purpose: every inference API (OpenAI chat, legacy completions, Ollama chat and generate) ends in one canonical options
dict that is forwarded to a contributor's node and on to Ollama. check_options validates the allow-listed keys and
cap_output bounds the output length, so one request cannot keep a peer's GPU busy until the job timeout (num_predict
-1 means "no limit" in Ollama).

Inputs / trust boundaries: client JSON (untrusted); the cap is operator configuration (GATEWAY_MAX_OUTPUT_TOKENS).

Security controls:
  - CWE-20: allow-list of keys, strict types and ranges, null treated as absent, anything invalid answers 400.
  - CWE-770 / NIST SC-5 / OWASP API4: output length always bounded by the operator's cap (absent, -1/-2 and larger
    values become the cap; the client sees finish_reason "length"); num_ctx and stop lists bounded.

Dependencies: standard library only.
"""
from __future__ import annotations

import math
from typing import Any, Dict, Optional

# Forwarded generation options; every other key is dropped.
OPTION_KEYS = ("temperature", "num_predict", "top_p", "top_k", "seed", "stop", "num_ctx")
MAX_NUM_CTX = 131072  # 128k tokens, the largest window of the models this network targets
MAX_STOPS = 16  # Ollama APIs; the OpenAI APIs keep OpenAI's own limit of 4 (checked in their parsers)
MAX_STOP_BYTES = 200
MAX_SEED = 1 << 53  # the range a JSON number holds exactly
DEFAULT_MAX_OUTPUT = 4096


def _int(v: Any) -> Optional[int]:
    """v as an int when it is a JSON number holding an integer (bools are not numbers), else None."""
    if isinstance(v, bool) or not isinstance(v, (int, float)):
        return None
    if isinstance(v, float) and (not math.isfinite(v) or v != math.trunc(v)):
        return None
    return int(v)


def _num_in(v: Any, lo: float, hi: float) -> bool:
    return isinstance(v, (int, float)) and not isinstance(v, bool) and math.isfinite(v) and lo <= v <= hi


def check_options(o: Dict[str, Any]) -> Optional[str]:
    """Validate the canonical options in place; return a 400 message, or None. Null values are removed.

    Allowed: temperature 0..2, top_p 0..1, top_k integer 0..1000, seed integer |seed| <= 2^53, num_ctx integer
    1..131072, num_predict integer >= 1 or -1/-2 (Ollama's "no limit", capped later), stop a string or up to 16
    strings of at most 200 bytes. Unknown keys are dropped (deny by default).
    """
    for k in list(o):
        v = o[k]
        if v is None or k not in OPTION_KEYS:
            del o[k]  # SECURITY: unknown keys never reach a node
            continue
        if k == "temperature" and not _num_in(v, 0, 2):
            return "temperature must be a number from 0 to 2"
        if k == "top_p" and not _num_in(v, 0, 1):
            return "top_p must be a number from 0 to 1"
        if k == "top_k":
            i = _int(v)
            if i is None or not 0 <= i <= 1000:
                return "top_k must be an integer from 0 to 1000"
        if k == "seed":
            i = _int(v)
            if i is None or abs(i) > MAX_SEED:
                return "seed must be an integer"
        if k == "num_ctx":
            i = _int(v)
            if i is None or not 1 <= i <= MAX_NUM_CTX:
                return f"num_ctx must be an integer from 1 to {MAX_NUM_CTX}"
        if k == "num_predict":
            i = _int(v)
            if i is None or (i < 1 and i not in (-1, -2)):
                return "max_tokens / num_predict must be a positive integer"
            o[k] = i
        if k == "stop":
            if isinstance(v, str):
                v = [v]
            if not (isinstance(v, list) and len(v) <= MAX_STOPS
                    and all(isinstance(x, str) and len(x.encode()) <= MAX_STOP_BYTES for x in v)):
                return "invalid stop"
            o[k] = list(v)
    return None


def cap_output(o: Dict[str, Any], cap: int) -> None:
    """Set num_predict to cap when absent or "no limit" (-1, -2), and lower a larger value to cap (CWE-770)."""
    if cap < 1:
        cap = DEFAULT_MAX_OUTPUT  # a Config built without validation: still bounded (fail closed)
    v = o.get("num_predict")
    if not isinstance(v, int) or isinstance(v, bool) or v < 1 or v > cap:
        o["num_predict"] = cap
