//! The `embed` command (NODE-SPEC 3.2 "Embeddings"): embedding vectors from a model this node has loaded.
//!
//! Purpose: the gateway's OpenAI- and Ollama-style embeddings routes (and the context pool's dense retrieval) can use
//! this node, not only nodes reached over HTTP. Same behaviour as the Go node (`embed.go`), the Python node
//! (`p2pnode/embed.py`) and the TypeScript node (`src/embed.ts`).
//!
//! Inputs: a verified `embed{request_id, model_digest, input[], truncate?, dimensions?, options?{context_tokens},
//! origin?}`; `node.rs` has already applied the run_inference policy to it. The text is the client's prompt data.
//! Outputs: `{dims, vectors_b64[], prompt_eval_count}`: one standard base64 string of `dims` little-endian float32
//! values per input, in input order.
//! Trust boundary: the backend's answer is untrusted (a shared or remote Ollama), so it is checked before it goes back.
//!
//! Security controls:
//!   - input bounds: 1-256 non-empty strings, at most 8 MiB together; dimensions a whole number 1-65536; only a whole
//!     positive context_tokens up to 2^20 is passed on (CWE-20, CWE-400);
//!   - the backend's answer: exactly one vector per input, equal lengths 1-65536, finite numbers that fit a float32,
//!     and at most 32 MiB of vectors in total (CWE-20, CWE-400);
//!   - fixed error messages; nothing of the text or the backend's error is echoed (CWE-209, CWE-532).
//!
//! Dependencies: serde_json and the crate's base64 helper (both already used by the node).

use crate::crypto::base64_encode;
use serde_json::{json, Map, Value};
use std::time::Duration;

/// Listed in capabilities `features` (NODE-SPEC 3.2).
pub const FEATURE: &str = "embed_v1";
pub const MAX_INPUTS: usize = 256;
pub const MAX_INPUT_BYTES: usize = 8 << 20;
pub const MAX_DIMS: usize = 65536;
/// inputs x dims x 4 bytes of float32.
pub const MAX_OUT_BYTES: usize = 32 << 20;
/// Backend deadline of one embed request.
pub const TIMEOUT: Duration = Duration::from_secs(120);
/// Executor job id prefix of an embed request (never sent anywhere).
pub const JOB_PREFIX: &str = "embed:";

/// A refused embed: `code` is the NODE-SPEC error code, `msg` is fixed text.
#[derive(Debug, PartialEq, Eq)]
pub struct EmbedError {
    pub code: &'static str,
    pub msg: &'static str,
}

fn bad(msg: &'static str) -> EmbedError {
    EmbedError {
        code: "invalid_argument",
        msg,
    }
}

/// A JSON number (never a bool) that is a whole number in [lo, hi].
fn whole(v: &Value, lo: f64, hi: f64) -> Option<u64> {
    let f = v.as_f64()?;
    (f.is_finite() && f.fract() == 0.0 && f >= lo && f <= hi).then_some(f as u64)
}

fn valid_id(s: &str) -> bool {
    (1..=64).contains(&s.len())
        && s.bytes()
            .all(|b| b.is_ascii_alphanumeric() || b == b'_' || b == b'-')
}

/// Check an embed body. Returns the request id and the Ollama `/api/embed` fields (without the model name).
///
/// # Errors
/// `invalid_argument` with a fixed message.
///
/// SECURITY: allow-list of fields and bounds (CWE-20, CWE-400); unknown fields are dropped.
pub fn parse(body: &Value) -> Result<(String, Value), EmbedError> {
    let rid = body["request_id"]
        .as_str()
        .filter(|s| valid_id(s))
        .ok_or(bad("bad request_id"))?;
    let items = body["input"]
        .as_array()
        .filter(|a| (1..=MAX_INPUTS).contains(&a.len()))
        .ok_or(bad("input must hold 1 to 256 strings"))?;
    let mut total = 0usize;
    let mut input = Vec::with_capacity(items.len());
    for s in items {
        let s = s
            .as_str()
            .filter(|s| !s.is_empty())
            .ok_or(bad("input must hold 1 to 256 strings"))?;
        total += s.len();
        if total > MAX_INPUT_BYTES {
            return Err(bad("input too large"));
        }
        input.push(Value::String(s.to_string()));
    }
    let mut req = Map::new();
    req.insert("input".into(), Value::Array(input));
    match &body["truncate"] {
        Value::Null => {}
        Value::Bool(b) => {
            req.insert("truncate".into(), json!(b));
        }
        _ => return Err(bad("truncate must be a boolean")),
    }
    if !body["dimensions"].is_null() {
        let d = whole(&body["dimensions"], 1.0, MAX_DIMS as f64)
            .ok_or(bad("dimensions out of range"))?;
        req.insert("dimensions".into(), json!(d));
    }
    // The policy has already bounded context_tokens (context_too_large); only a whole positive number is passed on.
    if let Some(c) = whole(&body["options"]["context_tokens"], 1.0, (1u64 << 20) as f64) {
        req.insert("options".into(), json!({ "num_ctx": c }));
    }
    Ok((rid.to_string(), Value::Object(req)))
}

/// The common length of `want` vectors of 1-MAX_DIMS finite numbers that fit a float32, or 0.
///
/// SECURITY: the backend's answer is untrusted (CWE-20).
pub fn check_vectors(vecs: &Value, want: usize) -> usize {
    let Some(list) = vecs.as_array().filter(|l| l.len() == want && want > 0) else {
        return 0;
    };
    let Some(dims) = list[0]
        .as_array()
        .map(|v| v.len())
        .filter(|d| (1..=MAX_DIMS).contains(d))
    else {
        return 0;
    };
    for v in list {
        let Some(v) = v.as_array().filter(|v| v.len() == dims) else {
            return 0;
        };
        // serde_json numbers are always finite; a bool or string has no as_f64.
        if !v.iter().all(|f| {
            f.as_f64()
                .is_some_and(|f| f.is_finite() && f.abs() <= f32::MAX as f64)
        }) {
            return 0;
        }
    }
    dims
}

/// Turn the backend's `/api/embed` answer into the `embed` result object.
///
/// # Errors
/// `internal` for an invalid answer, `resource_exhausted` when the vectors are too large.
pub fn pack(answer: &Value, want: usize) -> Result<Value, EmbedError> {
    let vecs = &answer["embeddings"];
    let dims = check_vectors(vecs, want);
    if dims == 0 {
        return Err(EmbedError {
            code: "internal",
            msg: "backend returned invalid embeddings",
        });
    }
    // SECURITY: output bound before any allocation for the packed vectors (CWE-400).
    if want * dims * 4 > MAX_OUT_BYTES {
        return Err(EmbedError {
            code: "resource_exhausted",
            msg: "embeddings too large",
        });
    }
    let mut buf = Vec::with_capacity(4 * dims);
    let out: Vec<Value> = vecs
        .as_array()
        .unwrap()
        .iter()
        .map(|v| {
            buf.clear();
            for f in v.as_array().unwrap() {
                buf.extend_from_slice(&(f.as_f64().unwrap() as f32).to_le_bytes());
            }
            Value::String(base64_encode(&buf))
        })
        .collect();
    let pt = answer["prompt_eval_count"]
        .as_f64()
        .filter(|p| *p > 0.0 && *p < 1e9)
        .map(|p| p as u64)
        .unwrap_or(0);
    Ok(json!({"dims": dims, "vectors_b64": out, "prompt_eval_count": pt}))
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn parse_bounds() {
        assert!(parse(&json!({"request_id": "a", "input": ["x"]})).is_ok());
        for b in [
            json!({"request_id": "a b", "input": ["x"]}),
            json!({"request_id": "a", "input": []}),
            json!({"request_id": "a", "input": "x"}),
            json!({"request_id": "a", "input": [1]}),
            json!({"request_id": "a", "input": [""]}),
            json!({"request_id": "a", "input": ["x"], "dimensions": 2.5}),
            json!({"request_id": "a", "input": ["x"], "dimensions": true}),
            json!({"request_id": "a", "input": ["x"], "truncate": "yes"}),
        ] {
            assert_eq!(parse(&b).unwrap_err().code, "invalid_argument", "{b}");
        }
        let (_, r) = parse(&json!({"request_id": "a", "input": ["x"], "options": {"context_tokens": 0.5, "evil": 1}, "x": 1})).unwrap();
        assert_eq!(r, json!({"input": ["x"]}));
    }

    #[test]
    fn pack_round_trip() {
        let r = pack(
            &json!({"embeddings": [[1.0, -0.5]], "prompt_eval_count": 3}),
            1,
        )
        .unwrap();
        assert_eq!(r["dims"], 2);
        assert_eq!(r["prompt_eval_count"], 3);
        let b = crate::crypto::base64_decode(r["vectors_b64"][0].as_str().unwrap()).unwrap();
        assert_eq!(b, [1.0f32.to_le_bytes(), (-0.5f32).to_le_bytes()].concat());
        assert_eq!(
            pack(&json!({"embeddings": [[1e39]]}), 1).unwrap_err().code,
            "internal"
        );
    }
}
