"""The ``model_info`` command (NODE-SPEC 3.2 "Model metadata"): an allow-listed record of a loaded model's metadata.

Purpose: the gateway's ``POST /api/show`` can describe models that live only on contributor nodes (family, size,
quantization, capabilities, context length). Same behaviour as the Go node (``model_info.go``).

Inputs: a verified ``model_info{request_id, model_digest, origin?}``; the node (``node.py``) has already applied the
``run_inference`` policy to it.
Outputs: ``{details{...}, model_info{...}, capabilities[]}``.
Trust boundary: the backend's ``/api/show`` answer is untrusted (a shared or remote Ollama). It is reduced to an
allow-list; the modelfile, template, parameters, license and tokenizer data are never sent (they can name paths on
this machine and are large; CWE-200, CWE-400).

Security controls:
  - request_id pattern (CWE-20); at most MAX_RUNNING requests at once, off the heartbeat loop, a 10 s idle limit and a
    4 MiB read bound on the backend call (CWE-400, CWE-770);
  - only allow-listed keys with fixed patterns, whole numbers and known capability words pass (CWE-20, CWE-116); the
    gateway checks the same rules again;
  - fixed error messages; nothing of the backend's error is echoed (CWE-209).
Dependencies: standard library only (``re``, ``math``).
"""
import math
import re

FEATURE = "model_info_v1"  # listed in capabilities "features" (NODE-SPEC 3.2)
MAX_BYTES = 4 << 20  # backend /api/show answer bound
MAX_RUNNING = 2
MAX_ENTRIES = 16
MAX_FAMILIES = 8
TIMEOUT_S = 10

_ID_RE = re.compile(r"[A-Za-z0-9_-]{1,64}")
_DETAILS = {"format": re.compile(r"[a-z0-9_]{1,16}"), "family": re.compile(r"[A-Za-z0-9_.-]{1,32}"),
            "parameter_size": re.compile(r"[0-9]{1,6}(\.[0-9]{1,3})?[KMBT]?"),
            "quantization_level": re.compile(r"[A-Za-z0-9_]{1,16}")}
_ARCH_RE = re.compile(r"[a-z0-9_-]{1,32}")
_KEY_RE = re.compile(r"[a-z0-9_-]{1,32}\.(context_length|embedding_length|block_count|attention\.head_count|"
                     r"attention\.head_count_kv|feed_forward_length|vocab_size)")
CAPABILITIES = ("completion", "tools", "insert", "vision", "embedding", "thinking")


def valid_id(body):
    """True when ``body["request_id"]`` is the gateway's request id pattern."""
    rid = body.get("request_id")
    return isinstance(rid, str) and bool(_ID_RE.fullmatch(rid))


def _whole(v):
    """True for a JSON number (never a bool) that is a whole number 0 to 2^53."""
    return isinstance(v, (int, float)) and not isinstance(v, bool) and math.isfinite(v) and v == int(v) and \
        0 <= v < 2 ** 53


def reduce(answer):
    """Keep the allow-listed parts of a backend ``/api/show`` answer.

    :param answer: the decoded answer (any JSON value).
    :returns: ``{"details": {...}, "model_info": {...}, "capabilities": [...]}`` (possibly empty parts).
    SECURITY: untrusted backend output (CWE-20, CWE-116).
    """
    answer = answer if isinstance(answer, dict) else {}
    details = {}
    d = answer.get("details")
    if isinstance(d, dict):
        for key, rx in _DETAILS.items():
            v = d.get(key)
            if isinstance(v, str) and rx.fullmatch(v):
                details[key] = v
        fams = d.get("families")
        if isinstance(fams, list):
            ok = [f for f in fams if isinstance(f, str) and _DETAILS["family"].fullmatch(f)][:MAX_FAMILIES]
            if ok:
                details["families"] = ok
    info = {}
    m = answer.get("model_info")
    if isinstance(m, dict):
        for key, v in m.items():
            if len(info) >= MAX_ENTRIES:
                break
            if key == "general.architecture":
                if isinstance(v, str) and _ARCH_RE.fullmatch(v):
                    info[key] = v
            elif (key == "general.parameter_count" or (isinstance(key, str) and _KEY_RE.fullmatch(key))) and _whole(v):
                info[key] = int(v)
    caps = []
    c = answer.get("capabilities")
    if isinstance(c, list):
        for x in c:
            if isinstance(x, str) and x in CAPABILITIES and x not in caps:
                caps.append(x)
    return {"details": details, "model_info": info, "capabilities": caps}
