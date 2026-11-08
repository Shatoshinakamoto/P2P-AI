"""Local resource policy gate (NODE-SPEC section 4). SECURITY: deny by default, closed op set, hard 2-model cap
(CWE-78 no exec surface, CWE-770 resource limits, ASVS V4, NIST AC-3/AC-6)."""

HARD_MAX_MODELS = 2
OPS = ("HEALTH_CHECK", "CANCEL_JOB", "LOAD_MODEL", "UNLOAD_MODEL", "RUN_INFERENCE")
ORIGINS = {
    "PUBLIC": None, "PRIVATE": ("owner",), "TRUSTED": ("owner", "trusted"), "ADMIN_ONLY": ("admin",),
}


def is_hex_digest(s):
    return isinstance(s, str) and len(s) == 64 and all(c in "0123456789abcdef" for c in s)


def _overloaded(p, st):
    """True when GPU, CPU or RAM use, or temperature, is above its limit (equal passes)."""
    return st["gpu_util_pct"] > p["max_gpu_util_pct"] or st["cpu_util_pct"] > p["max_cpu_util_pct"] \
        or st["temp_c"] > p["max_temp_c"] or st["ram_util_pct"] > p["max_ram_util_pct"]


def authorize(p, req, st):
    """Return 'ok' or a policy error code string.

    ``p``: operator policy; ``req``: the command (``model_size_bytes`` comes from the node's own Ollama tags, never the
    gateway); ``st``: live state (``ram_util_pct``, ``mem_free_bytes`` = -1 when unknown).
    SECURITY: resource admission refuses gateway overcommit: no new model is loaded on an overloaded host or when it
    can't fit in free RAM + VRAM (NODE-SPEC section 4; CWE-770, CWE-400; NIST SC-5, SC-6).
    """
    if not p.get("enabled") or p.get("mode") == "DISABLED":
        return "disabled"
    if req["gateway_id"] not in p["trusted_gateways"]:
        return "untrusted_gateway"
    op = req["op"]
    loaded = set(st["loaded"])
    if op in ("HEALTH_CHECK", "CANCEL_JOB"):
        return "ok"
    if op == "LOAD_MODEL":
        d = req["model_digest"]
        if not is_hex_digest(d):
            return "bad_digest"
        if d not in p["allowed_digests"]:
            return "model_not_allowed"
        cap = min(p["max_loaded_models"], HARD_MAX_MODELS)
        if d not in loaded and len(loaded) >= cap:
            return "too_many_models"
        if d not in loaded:  # loading an already loaded model is a no-op, so it needs no capacity
            if _overloaded(p, st):
                return "overloaded"
            if st["mem_free_bytes"] >= 0 and req["model_size_bytes"] > st["mem_free_bytes"]:
                return "insufficient_memory"
        return "ok"
    if op == "UNLOAD_MODEL":
        return "ok" if req["model_digest"] in loaded else "not_loaded"
    if op == "RUN_INFERENCE":
        allowed = ORIGINS.get(p["mode"])
        if allowed is not None and req.get("origin", "public") not in allowed:
            return "origin_denied"
        if req["model_digest"] not in loaded:
            return "not_loaded"
        if req["context_tokens"] < 0 or req["context_tokens"] > p["max_context_tokens"]:
            return "context_too_large"
        if _overloaded(p, st):
            return "overloaded"
        return "ok"
    return "unknown_op"  # SECURITY: anything outside the closed set is denied
