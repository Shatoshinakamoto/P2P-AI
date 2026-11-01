// Local resource policy gate (NODE-SPEC section 4). SECURITY: deny by default, closed op set, hard 2-model cap.
import { HARD_MAX_MODELS } from "./config.js";

export interface Policy {
  enabled: boolean; mode: string; trusted_gateways: string[]; allowed_digests: string[]; max_loaded_models: number;
  max_context_tokens: number; max_gpu_util_pct: number; max_cpu_util_pct: number; max_temp_c: number;
}
export interface PState { loaded: string[]; gpu_util_pct: number; cpu_util_pct: number; temp_c: number }
export interface PRequest { gateway_id: string; op: string; model_digest: string; context_tokens: number; origin?: string }

const ORIGINS: Record<string, string[] | null> = {
  PUBLIC: null, PRIVATE: ["owner"], TRUSTED: ["owner", "trusted"], ADMIN_ONLY: ["admin"],
};

export const isHexDigest = (s: unknown): boolean => typeof s === "string" && /^[0-9a-f]{64}$/.test(s);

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
      return "ok";
    }
    case "UNLOAD_MODEL": return loaded.has(r.model_digest) ? "ok" : "not_loaded";
    case "RUN_INFERENCE": {
      const allowed = ORIGINS[p.mode];
      if (allowed && !allowed.includes(r.origin ?? "public")) return "origin_denied";
      if (!loaded.has(r.model_digest)) return "not_loaded";
      if (r.context_tokens < 0 || r.context_tokens > p.max_context_tokens) return "context_too_large";
      if (s.gpu_util_pct > p.max_gpu_util_pct || s.cpu_util_pct > p.max_cpu_util_pct || s.temp_c > p.max_temp_c) return "overloaded";
      return "ok";
    }
    default: return "unknown_op"; // SECURITY: anything outside the closed set is denied
  }
}
