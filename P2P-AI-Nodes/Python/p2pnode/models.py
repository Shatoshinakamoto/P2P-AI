"""Hardware-aware model selection (NODE-SPEC section 5)."""

HARD_MAX_MODELS = 2
CPU_MAX_PARAMS_B = 14.0
FAST_TIER_PARAMS_B = 4.0

DEFAULT_CATALOG = [
    {"name": "llama3.2:1b", "params_b": 1.2, "size_gb": 1.3},
    {"name": "llama3.2:3b", "params_b": 3.2, "size_gb": 2.0},
    {"name": "qwen2.5:7b", "params_b": 7.6, "size_gb": 4.7},
    {"name": "llama3.1:8b", "params_b": 8.0, "size_gb": 4.9},
    {"name": "qwen2.5:14b", "params_b": 14.8, "size_gb": 9.0},
    {"name": "qwen2.5:32b", "params_b": 32.8, "size_gb": 20.0},
    {"name": "llama3.1:70b", "params_b": 70.6, "size_gb": 40.0},
]


def select_models(hw, catalog=None, max_models=2):
    catalog = DEFAULT_CATALOG if catalog is None else catalog
    cap = min(max_models, HARD_MAX_MODELS)
    if cap <= 0:
        return []
    gpu = max([g.get("vram_gb", 0) for g in hw.get("gpus", [])] or [0])
    if gpu > 0:
        budget, limit = gpu * 0.9, float("inf")
    else:
        budget, limit = hw.get("ram_gb", 0) * 0.5, CPU_MAX_PARAMS_B
    cands = sorted((m for m in catalog if m["size_gb"] <= budget and m["params_b"] <= limit),
                   key=lambda m: (-m["params_b"], m["name"]))
    if not cands:
        return []
    out = [cands[0]["name"]]
    if cap >= 2:
        remaining = budget - cands[0]["size_gb"]
        for m in cands[1:]:
            if m["size_gb"] <= remaining and m["params_b"] <= FAST_TIER_PARAMS_B:
                out.append(m["name"])
                break
    return out
