//! The `model_info` command (NODE-SPEC 3.2 "Model metadata"): an allow-listed record of a loaded model's metadata.
//!
//! Purpose: the gateway's `POST /api/show` can describe models that live only on contributor nodes (family, size,
//! quantization, capabilities, context length). Same behaviour as the Go node (`model_info.go`), the Python node
//! (`p2pnode/model_info.py`) and the TypeScript node (`src/model_info.ts`).
//!
//! Inputs: a verified `model_info{request_id, model_digest, origin?}`; `node.rs` has already applied the
//! run_inference policy to it.
//! Outputs: `{details{...}, model_info{...}, capabilities[]}`.
//! Trust boundary: the backend's `/api/show` answer is untrusted (a shared or remote Ollama). It is reduced to an
//! allow-list; the modelfile, template, parameters, license and tokenizer data are never sent (they can name paths on
//! this machine and are large; CWE-200, CWE-400).
//!
//! Security controls:
//!   - request_id pattern (CWE-20); at most MAX_RUNNING at once, a 10 s timeout and a 4 MiB read bound on the backend
//!     call (CWE-400, CWE-770);
//!   - only allow-listed keys with fixed patterns, whole numbers and known capability words pass (CWE-20, CWE-116);
//!     the gateway checks the same rules again;
//!   - fixed error messages; nothing of the backend's error is echoed (CWE-209).
//!
//! Dependencies: serde_json (already used by the node). The patterns are checked by hand, so no regex crate is added.

use serde_json::{json, Map, Value};
use std::time::Duration;

/// Listed in capabilities `features` (NODE-SPEC 3.2).
pub const FEATURE: &str = "model_info_v1";
/// Backend /api/show answer bound.
pub const MAX_BYTES: u64 = 4 << 20;
/// Concurrent model_info commands.
pub const MAX_RUNNING: usize = 2;
/// Backend deadline of one model_info request.
pub const TIMEOUT: Duration = Duration::from_secs(10);
const MAX_ENTRIES: usize = 16;
const MAX_FAMILIES: usize = 8;
const CAPABILITIES: [&str; 6] = [
    "completion",
    "tools",
    "insert",
    "vision",
    "embedding",
    "thinking",
];
const NUMERIC_FIELDS: [&str; 7] = [
    "context_length",
    "embedding_length",
    "block_count",
    "attention.head_count",
    "attention.head_count_kv",
    "feed_forward_length",
    "vocab_size",
];

/// True when every byte of `s` passes `ok` and its length is `lo..=hi`.
fn chars(s: &str, lo: usize, hi: usize, ok: fn(u8) -> bool) -> bool {
    (lo..=hi).contains(&s.len()) && s.bytes().all(ok)
}
fn lower_word(c: u8) -> bool {
    c.is_ascii_lowercase() || c.is_ascii_digit() || c == b'_'
}
fn arch_char(c: u8) -> bool {
    lower_word(c) || c == b'-'
}
fn family_char(c: u8) -> bool {
    c.is_ascii_alphanumeric() || c == b'_' || c == b'.' || c == b'-'
}
fn quant_char(c: u8) -> bool {
    c.is_ascii_alphanumeric() || c == b'_'
}

/// `^[0-9]{1,6}(\.[0-9]{1,3})?[KMBT]?$`
fn param_size(s: &str) -> bool {
    let s = s.strip_suffix(['K', 'M', 'B', 'T']).unwrap_or(s);
    let (int, frac) = match s.split_once('.') {
        Some((i, f)) => (i, Some(f)),
        None => (s, None),
    };
    let digits = |x: &str, hi: usize| chars(x, 1, hi, |c| c.is_ascii_digit());
    digits(int, 6)
        && match frac {
            Some(f) => digits(f, 3),
            None => true,
        }
}

/// `<arch>.<numeric field>` with the arch pattern before the first dot.
fn numeric_key(k: &str) -> bool {
    match k.split_once('.') {
        Some((arch, field)) => chars(arch, 1, 32, arch_char) && NUMERIC_FIELDS.contains(&field),
        None => false,
    }
}

/// A JSON number that is a whole number 0 to 2^53.
fn whole(v: &Value) -> Option<Value> {
    if let Some(u) = v.as_u64() {
        return (u < 1 << 53).then(|| json!(u));
    }
    let f = v.as_f64()?;
    ((0.0..9007199254740992.0).contains(&f) && f.fract() == 0.0).then(|| json!(f as u64))
}

/// True when `body.request_id` is the gateway's request id pattern.
pub fn valid_id(body: &Value) -> bool {
    body["request_id"].as_str().is_some_and(|s| {
        chars(s, 1, 64, |c| {
            c.is_ascii_alphanumeric() || c == b'_' || c == b'-'
        })
    })
}

/// Keep the allow-listed parts of a backend /api/show answer.
/// SECURITY: untrusted backend output (CWE-20, CWE-116).
pub fn reduce(answer: &Value) -> Value {
    let mut details = Map::new();
    if let Some(d) = answer["details"].as_object() {
        type Check = (&'static str, fn(&str) -> bool);
        let checks: [Check; 4] = [
            ("format", |s| chars(s, 1, 16, lower_word)),
            ("family", |s| chars(s, 1, 32, family_char)),
            ("parameter_size", param_size),
            ("quantization_level", |s| chars(s, 1, 16, quant_char)),
        ];
        for (k, ok) in checks {
            if let Some(s) = d.get(k).and_then(Value::as_str).filter(|s| ok(s)) {
                details.insert(k.into(), json!(s));
            }
        }
        if let Some(list) = d.get("families").and_then(Value::as_array) {
            let fams: Vec<&str> = list
                .iter()
                .filter_map(Value::as_str)
                .filter(|s| chars(s, 1, 32, family_char))
                .take(MAX_FAMILIES)
                .collect();
            if !fams.is_empty() {
                details.insert("families".into(), json!(fams));
            }
        }
    }
    let mut info = Map::new();
    if let Some(m) = answer["model_info"].as_object() {
        for (k, v) in m {
            if info.len() >= MAX_ENTRIES {
                break;
            }
            if k == "general.architecture" {
                if let Some(s) = v.as_str().filter(|s| chars(s, 1, 32, arch_char)) {
                    info.insert(k.clone(), json!(s));
                }
            } else if k == "general.parameter_count" || numeric_key(k) {
                if let Some(n) = whole(v) {
                    info.insert(k.clone(), n);
                }
            }
        }
    }
    let mut caps: Vec<&str> = Vec::new();
    if let Some(list) = answer["capabilities"].as_array() {
        for s in list.iter().filter_map(Value::as_str) {
            if CAPABILITIES.contains(&s) && !caps.contains(&s) {
                caps.push(s);
            }
        }
    }
    json!({"details": details, "model_info": info, "capabilities": caps})
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn keeps_the_allow_list() {
        let out = reduce(&json!({"modelfile": "FROM /x", "template": "t",
            "details": {"format": "gguf", "family": "llama", "families": ["llama"], "parameter_size": "8.0B",
                        "quantization_level": "Q4_K_M", "parent_model": "/tmp"},
            "model_info": {"general.architecture": "llama", "general.parameter_count": 8030261248u64,
                           "llama.context_length": 131072, "llama.attention.head_count_kv": 8,
                           "tokenizer.ggml.tokens": ["a"]},
            "capabilities": ["completion", "tools", "admin"]}));
        assert_eq!(
            out["details"],
            json!({"format": "gguf", "family": "llama", "families": ["llama"],
            "parameter_size": "8.0B", "quantization_level": "Q4_K_M"})
        );
        assert_eq!(
            out["model_info"],
            json!({"general.architecture": "llama", "general.parameter_count": 8030261248u64,
            "llama.context_length": 131072, "llama.attention.head_count_kv": 8})
        );
        assert_eq!(out["capabilities"], json!(["completion", "tools"]));
        assert_eq!(out.as_object().unwrap().len(), 3);
    }

    #[test]
    fn drops_hostile_values() {
        let mut big = Map::new();
        for i in 0..40 {
            big.insert(format!("a{i:02}.context_length"), json!(i));
        }
        let out = reduce(
            &json!({"details": {"format": "GGUF\n", "family": "a".repeat(33), "parameter_size": "1e9",
            "families": "llama"}, "model_info": big, "capabilities": ["vision", "vision", 3, "Tools"]}),
        );
        assert_eq!(out["details"], json!({}));
        assert_eq!(out["model_info"].as_object().unwrap().len(), 16);
        assert_eq!(out["capabilities"], json!(["vision"]));
        let half = reduce(
            &json!({"model_info": {"llama.context_length": 1.5, "llama.block_count": -1,
            "x.vocab_size": true, "a.b.context_length": 1}}),
        );
        assert_eq!(half["model_info"], json!({}));
        for v in [json!(null), json!("x"), json!([]), json!(3)] {
            assert_eq!(
                reduce(&v),
                json!({"details": {}, "model_info": {}, "capabilities": []})
            );
        }
        for (s, ok) in [
            ("1.2B", true),
            ("70B", true),
            ("0.5", true),
            ("1234567B", false),
            ("1.2345B", false),
            ("B", false),
            (".5B", false),
            ("1.B", false),
        ] {
            assert_eq!(param_size(s), ok, "{s}");
        }
        assert!(valid_id(&json!({"request_id": "mi_ab-1"})));
        assert!(!valid_id(&json!({"request_id": "has space"})));
        assert!(!valid_id(&json!({"request_id": "x".repeat(65)})));
    }
}
