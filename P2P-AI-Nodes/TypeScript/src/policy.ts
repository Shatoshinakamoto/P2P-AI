// Local resource policy gate (NODE-SPEC section 4). SECURITY: deny by default, closed op set, hard 2-model cap.
import { HARD_MAX_MODELS } from "./config.js";

export interface Policy {
  enabled: boolean; mode: string; trusted_gateways: string[]; allowed_digests: string[]; max_loaded_models: number;
  max_context_tokens: number; max_gpu_util_pct: number; max_cpu_util_pct: number; max_temp_c: number;
  max_ram_util_pct: number;
}
/** Live state, filled by the node itself. `mem_free_bytes` is -1 when RAM is unknown (NODE-SPEC section 4). */
export interface PState {
  loaded: string[]; gpu_util_pct: number; cpu_util_pct: number; temp_c: number; ram_util_pct: number; mem_free_bytes: number;
}
/** `model_size_bytes` comes from the node's own Ollama tags, never from the gateway; 0 when unknown. */
export interface PRequest {
  gateway_id: string; op: string; model_digest: string; context_tokens: number; origin?: string; model_size_bytes: number;
}

const ORIGINS: Record<string, string[] | null> = {
  PUBLIC: null, PRIVATE: ["owner"], TRUSTED: ["owner", "trusted"], ADMIN_ONLY: ["admin"],
};

export const isHexDigest = (s: unknown): boolean => typeof s === "string" && /^[0-9a-f]{64}$/.test(s);

/** GPU, CPU or RAM use, or temperature, above its limit (equal passes). */
const overloaded = (p: Policy, s: PState): boolean =>
  s.gpu_util_pct > p.max_gpu_util_pct || s.cpu_util_pct > p.max_cpu_util_pct || s.temp_c > p.max_temp_c ||
  s.ram_util_pct > p.max_ram_util_pct;

/**
 * Returns "ok" or a policy error code. SECURITY: resource admission refuses gateway overcommit: no new model is
 * loaded on an overloaded host or when it can't fit in free RAM + VRAM (NODE-SPEC section 4; CWE-770, CWE-400).
 */
export function authorize(p: Policy, r: PRequest, s: PState): string {
  if (!p.enabled || p.mode === "DISABLED") return "disabled";
  if (!p.trusted_gateways.includes(r.gateway_id)) return "untrusted_gateway";
  const loaded = new Set(s.loaded);
  switch (r.op) {
    case "HEALTH_CHECK": case "CANCEL_JOB": return "ok";
    case "LOAD_MODEL": {
      if (!isHexDigest(r.model_digest)) return "bad_digest";
      if (!p.allowed_digests.includes(r.model_digest)) return "model_not_allowed";
      const cap = Math.min(p.max_loaded_models, HARD_MAX_MODELS);
      if (!loaded.has(r.model_digest) && loaded.size >= cap) return "too_many_models";
      if (!loaded.has(r.model_digest)) { // loading an already loaded model is a no-op, so it needs no capacity
        if (overloaded(p, s)) return "overloaded";
        if (s.mem_free_bytes >= 0 && r.model_size_bytes > s.mem_free_bytes) return "insufficient_memory";
      }
      return "ok";
    }
    case "UNLOAD_MODEL": return loaded.has(r.model_digest) ? "ok" : "not_loaded";
    case "RUN_INFERENCE": {
      const allowed = ORIGINS[p.mode];
      if (allowed && !allowed.includes(r.origin ?? "public")) return "origin_denied";
      if (!loaded.has(r.model_digest)) return "not_loaded";
      if (r.context_tokens < 0 || r.context_tokens > p.max_context_tokens) return "context_too_large";
      if (overloaded(p, s)) return "overloaded";
      return "ok";
    }
    default: return "unknown_op"; // SECURITY: anything outside the closed set is denied
  }
}
