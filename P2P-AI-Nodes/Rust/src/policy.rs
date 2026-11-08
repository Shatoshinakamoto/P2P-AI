//! Local resource policy gate (NODE-SPEC section 4). SECURITY: deny by default, closed op set, hard 2-model cap.
use crate::config::HARD_MAX_MODELS;
use serde_json::Value;

pub struct Policy {
    pub enabled: bool,
    pub mode: String,
    pub trusted_gateways: Vec<String>,
    pub allowed_digests: Vec<String>,
    pub max_loaded_models: usize,
    pub max_context_tokens: f64,
    pub max_gpu_util_pct: f64,
    pub max_cpu_util_pct: f64,
    pub max_temp_c: f64,
    pub max_ram_util_pct: f64,
}
/// Live state, filled by the node itself. `mem_free_bytes` is -1 when RAM is unknown (NODE-SPEC section 4).
pub struct PState {
    pub loaded: Vec<String>,
    pub gpu_util_pct: f64,
    pub cpu_util_pct: f64,
    pub temp_c: f64,
    pub ram_util_pct: f64,
    pub mem_free_bytes: i64,
}
/// The command being authorized. `model_size_bytes` comes from the node's own Ollama tags, never from the gateway;
/// 0 when unknown.
pub struct PRequest {
    pub gateway_id: String,
    pub op: String,
    pub model_digest: String,
    pub context_tokens: f64,
    pub origin: String,
    pub model_size_bytes: i64,
}

fn strs(v: &Value) -> Vec<String> {
    v.as_array()
        .map(|a| {
            a.iter()
                .filter_map(|x| x.as_str().map(String::from))
                .collect()
        })
        .unwrap_or_default()
}
fn st(v: &Value, k: &str) -> String {
    v.get(k).and_then(|x| x.as_str()).unwrap_or("").to_string()
}
fn nm(v: &Value, k: &str) -> f64 {
    v.get(k).and_then(|x| x.as_f64()).unwrap_or(0.0)
}

impl Policy {
    pub fn from_value(v: &Value) -> Self {
        Policy {
            enabled: v.get("enabled").and_then(|x| x.as_bool()).unwrap_or(false),
            mode: st(v, "mode"),
            trusted_gateways: strs(&v["trusted_gateways"]),
            allowed_digests: strs(&v["allowed_digests"]),
            max_loaded_models: nm(v, "max_loaded_models").max(0.0) as usize,
            max_context_tokens: nm(v, "max_context_tokens"),
            max_gpu_util_pct: nm(v, "max_gpu_util_pct"),
            max_cpu_util_pct: nm(v, "max_cpu_util_pct"),
            max_temp_c: nm(v, "max_temp_c"),
            max_ram_util_pct: nm(v, "max_ram_util_pct"),
        }
    }
}
impl PState {
    pub fn from_value(v: &Value) -> Self {
        PState {
            loaded: strs(&v["loaded"]),
            gpu_util_pct: nm(v, "gpu_util_pct"),
            cpu_util_pct: nm(v, "cpu_util_pct"),
            temp_c: nm(v, "temp_c"),
            ram_util_pct: nm(v, "ram_util_pct"),
            mem_free_bytes: v["mem_free_bytes"].as_i64().unwrap_or(-1),
        }
    }
}
impl PRequest {
    pub fn from_value(v: &Value) -> Self {
        PRequest {
            gateway_id: st(v, "gateway_id"),
            op: st(v, "op"),
            model_digest: st(v, "model_digest"),
            context_tokens: nm(v, "context_tokens"),
            origin: st(v, "origin"),
            model_size_bytes: v["model_size_bytes"].as_i64().unwrap_or(0),
        }
    }
}

pub fn is_hex_digest(s: &str) -> bool {
    s.len() == 64 && s.chars().all(|c| matches!(c, '0'..='9' | 'a'..='f'))
}

/// GPU, CPU or RAM use, or temperature, above its limit (equal passes).
fn overloaded(p: &Policy, s: &PState) -> bool {
    s.gpu_util_pct > p.max_gpu_util_pct
        || s.cpu_util_pct > p.max_cpu_util_pct
        || s.temp_c > p.max_temp_c
        || s.ram_util_pct > p.max_ram_util_pct
}

/// Returns "ok" or a policy error code (NODE-SPEC section 4). SECURITY: resource admission refuses gateway
/// overcommit: no new model is loaded on an overloaded host or when it can't fit in free RAM + VRAM (CWE-770, CWE-400).
pub fn authorize(p: &Policy, r: &PRequest, s: &PState) -> &'static str {
    if !p.enabled || p.mode == "DISABLED" {
        return "disabled";
    }
    if !p.trusted_gateways.contains(&r.gateway_id) {
        return "untrusted_gateway";
    }
    let loaded = |d: &str| s.loaded.iter().any(|x| x == d);
    match r.op.as_str() {
        "HEALTH_CHECK" | "CANCEL_JOB" => "ok",
        "LOAD_MODEL" => {
            if !is_hex_digest(&r.model_digest) {
                return "bad_digest";
            }
            if !p.allowed_digests.contains(&r.model_digest) {
                return "model_not_allowed";
            }
            if !loaded(&r.model_digest)
                && s.loaded.len() >= p.max_loaded_models.min(HARD_MAX_MODELS)
            {
                return "too_many_models";
            }
            if !loaded(&r.model_digest) {
                // Loading an already loaded model is a no-op, so it needs no capacity.
                if overloaded(p, s) {
                    return "overloaded";
                }
                if s.mem_free_bytes >= 0 && r.model_size_bytes > s.mem_free_bytes {
                    return "insufficient_memory";
                }
            }
            "ok"
        }
        "UNLOAD_MODEL" => {
            if loaded(&r.model_digest) {
                "ok"
            } else {
                "not_loaded"
            }
        }
        "RUN_INFERENCE" => {
            let o = if r.origin.is_empty() {
                "public"
            } else {
                r.origin.as_str()
            };
            let allowed: Option<&[&str]> = match p.mode.as_str() {
                "PRIVATE" => Some(&["owner"]),
                "TRUSTED" => Some(&["owner", "trusted"]),
                "ADMIN_ONLY" => Some(&["admin"]),
                _ => None,
            };
            if allowed.is_some_and(|a| !a.contains(&o)) {
                return "origin_denied";
            }
            if !loaded(&r.model_digest) {
                return "not_loaded";
            }
            if r.context_tokens < 0.0 || r.context_tokens > p.max_context_tokens {
                return "context_too_large";
            }
            if overloaded(p, s) {
                return "overloaded";
            }
            "ok"
        }
        _ => "unknown_op", // SECURITY: anything outside the closed set is denied
    }
}
