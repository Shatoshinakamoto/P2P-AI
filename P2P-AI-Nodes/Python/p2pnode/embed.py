"""The ``embed`` command (NODE-SPEC 3.2 "Embeddings"): embedding vectors from a model this node has loaded.

Purpose: the gateway's ``/v1/embeddings``, ``/api/embed`` and ``/api/embeddings`` routes (and the context pool's dense
retrieval) can use this node, not only nodes reached over HTTP. Same behaviour as the Go node (``embed.go``).

Inputs: a verified ``embed{request_id, model_digest, input[], truncate?, dimensions?, options?{context_tokens},
origin?}``; the node (``node.py``) has already applied the ``run_inference`` policy to it. The text is the client's
prompt data.
Outputs: ``{dims, vectors_b64[], prompt_eval_count}``: one standard base64 string of ``dims`` little-endian float32
values per input, in input order.
Trust boundary: the backend's answer is untrusted (a shared or remote Ollama), so it is checked before it goes back.

Security controls:
  - input bounds: 1-256 non-empty strings, at most 8 MiB together; dimensions a whole number 1-65536; only a whole
    positive ``context_tokens`` up to 2^20 is passed on (CWE-20, CWE-400);
  - the backend's answer: exactly one vector per input, equal lengths 1-65536, finite numbers that fit a float32, and
    at most 32 MiB of vectors in total (CWE-20, CWE-400);
  - fixed error messages; nothing of the text or the backend's error is echoed (CWE-209, CWE-532).
Dependencies: standard library only (``struct``, ``base64``, ``math``, ``re``).
"""
import base64
import math
import re
import struct

FEATURE = "embed_v1"  # listed in capabilities "features" (NODE-SPEC 3.2)
MAX_INPUTS = 256
MAX_INPUT_BYTES = 8 << 20
MAX_DIMS = 65536
MAX_OUT_BYTES = 32 << 20  # inputs x dims x 4 bytes of float32
TIMEOUT_S = 120  # backend deadline of one embed request
JOB_PREFIX = "embed:"  # executor job id of an embed request (never sent anywhere)
MAX_FLOAT32 = 3.4028234663852886e38

_ID_RE = re.compile(r"[A-Za-z0-9_-]{1,64}")


class EmbedError(Exception):
    """A refused embed: ``code`` is the NODE-SPEC error code, the message is fixed text."""

    def __init__(self, code, msg):
        super().__init__(msg)
        self.code = code


def _whole(v, lo, hi):
    """True for a JSON number (never a bool) that is a whole number in [lo, hi]."""
    return isinstance(v, (int, float)) and not isinstance(v, bool) and math.isfinite(v) and v == int(v) and lo <= v <= hi


def parse(body):
    """Check an embed body. Returns the request id and the Ollama ``/api/embed`` fields (without the model name).

    :param body: the decoded command body (dict).
    :raises EmbedError: ``invalid_argument`` with a fixed message.
    SECURITY: allow-list of fields and bounds (CWE-20, CWE-400).
    """
    rid = body.get("request_id")
    if not isinstance(rid, str) or not _ID_RE.fullmatch(rid):
        raise EmbedError("invalid_argument", "bad request_id")
    items = body.get("input")
    if not isinstance(items, list) or not 1 <= len(items) <= MAX_INPUTS:
        raise EmbedError("invalid_argument", "input must hold 1 to 256 strings")
    total = 0
    for s in items:
        if not isinstance(s, str) or not s:
            raise EmbedError("invalid_argument", "input must hold 1 to 256 strings")
        total += len(s.encode("utf-8", "surrogatepass"))
        if total > MAX_INPUT_BYTES:
            raise EmbedError("invalid_argument", "input too large")
    req = {"input": list(items)}
    if body.get("truncate") is not None:
        if not isinstance(body["truncate"], bool):
            raise EmbedError("invalid_argument", "truncate must be a boolean")
        req["truncate"] = body["truncate"]
    if body.get("dimensions") is not None:
        if not _whole(body["dimensions"], 1, MAX_DIMS):
            raise EmbedError("invalid_argument", "dimensions out of range")
        req["dimensions"] = int(body["dimensions"])
    opts = body.get("options") if isinstance(body.get("options"), dict) else {}
    # The policy has already bounded context_tokens (context_too_large); only a whole positive number is passed on.
    if _whole(opts.get("context_tokens"), 1, 1 << 20):
        req["options"] = {"num_ctx": int(opts["context_tokens"])}
    return rid, req


def check_vectors(vecs, want):
    """Return the common length of ``want`` vectors of 1-MAX_DIMS finite numbers that fit a float32, or 0.

    SECURITY: the backend's answer is untrusted (CWE-20).
    """
    if not isinstance(vecs, list) or len(vecs) != want or want == 0:
        return 0
    first = vecs[0]
    if not isinstance(first, list):
        return 0
    dims = len(first)
    if not 1 <= dims <= MAX_DIMS:
        return 0
    for v in vecs:
        if not isinstance(v, list) or len(v) != dims:
            return 0
        for f in v:
            if isinstance(f, bool) or not isinstance(f, (int, float)) or not math.isfinite(f) or abs(f) > MAX_FLOAT32:
                return 0
    return dims


def pack(answer, want):
    """Turn the backend's ``/api/embed`` answer into the ``embed`` result object.

    :raises EmbedError: ``internal`` for an invalid answer, ``resource_exhausted`` when the vectors are too large.
    """
    vecs = answer.get("embeddings") if isinstance(answer, dict) else None
    dims = check_vectors(vecs, want)
    if not dims:
        raise EmbedError("internal", "backend returned invalid embeddings")
    if want * dims * 4 > MAX_OUT_BYTES:
        raise EmbedError("resource_exhausted", "embeddings too large")
    fmt = "<%df" % dims
    out = [base64.b64encode(struct.pack(fmt, *v)).decode("ascii") for v in vecs]
    pt = answer.get("prompt_eval_count")
    pt = int(pt) if isinstance(pt, (int, float)) and not isinstance(pt, bool) and 0 < pt < 1e9 else 0
    return {"dims": dims, "vectors_b64": out, "prompt_eval_count": pt}
