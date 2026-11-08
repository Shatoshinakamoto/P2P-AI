//! options.rs: validation and bounds for client generation options (parity with the Go gateway's options.go and
//! the TypeScript gateway's options.ts).
//!
//! Purpose: every inference API (OpenAI chat, legacy completions, Ollama chat and generate) ends in one canonical
//! options object that is forwarded to a contributor's node and on to Ollama. `check_options` validates the
//! allow-listed keys and `cap_output` bounds the output length, so one request cannot keep a peer's GPU busy until
//! the job timeout (num_predict -1 means "no limit" in Ollama).
//!
//! Inputs / trust boundaries: client JSON (untrusted); the cap is operator configuration
//! (GATEWAY_MAX_OUTPUT_TOKENS).
//!
//! Security controls:
//!   - CWE-20: allow-list of keys, strict types and ranges, null treated as absent, anything invalid answers 400.
//!   - CWE-770 / NIST SC-5 / OWASP API4: output length always bounded by the operator's cap (absent, -1/-2 and
//!     larger values become the cap; the client sees finish_reason "length"); num_ctx and stop lists bounded.
//!
//! Dependencies: serde_json only.

use serde_json::{json, Map, Value};

/// Forwarded generation options; every other key is dropped.
pub const OPTION_KEYS: [&str; 7] = [
    "temperature",
    "num_predict",
    "top_p",
    "top_k",
    "seed",
    "stop",
    "num_ctx",
];
/// 128k tokens, the largest window of the models this network targets.
pub const MAX_NUM_CTX: f64 = 131072.0;
/// Ollama APIs; the OpenAI APIs keep OpenAI's own limit of 4 (checked in their parsers).
pub const MAX_STOPS: usize = 16;
pub const MAX_STOP_BYTES: usize = 200;
/// The range a JSON number holds exactly.
const MAX_SEED: f64 = 9_007_199_254_740_992.0; // 2^53
/// GATEWAY_MAX_OUTPUT_TOKENS default, and the fallback for a cap that was never validated.
pub const DEFAULT_MAX_OUTPUT: i64 = 4096;

fn num(v: &Value) -> Option<f64> {
    v.as_f64().filter(|f| f.is_finite())
}

fn num_in(v: &Value, lo: f64, hi: f64) -> bool {
    num(v).is_some_and(|f| f >= lo && f <= hi)
}

/// An integral JSON number (5 and 5.0 both count, as in the Go and TypeScript gateways).
fn int(v: &Value) -> Option<f64> {
    num(v).filter(|f| f.fract() == 0.0)
}

/// Validate the canonical options in place.
///
/// Allowed: temperature 0..2, top_p 0..1, top_k integer 0..1000, seed integer |seed| <= 2^53, num_ctx integer
/// 1..131072, num_predict integer >= 1 or -1/-2 (Ollama's "no limit", capped later), stop a string or up to 16
/// strings of at most 200 bytes (a string becomes a one-entry list). null values and unknown keys are removed.
///
/// Returns a 400 message, or None when valid.
/// SECURITY: deny by default; unknown keys never reach a node (CWE-20).
pub fn check_options(o: &mut Map<String, Value>) -> Option<String> {
    o.retain(|k, v| !v.is_null() && OPTION_KEYS.contains(&k.as_str()));
    for (k, v) in o.iter_mut() {
        let ok = match k.as_str() {
            "temperature" => num_in(v, 0.0, 2.0),
            "top_p" => num_in(v, 0.0, 1.0),
            "top_k" => int(v).is_some_and(|f| (0.0..=1000.0).contains(&f)),
            "seed" => int(v).is_some_and(|f| f.abs() <= MAX_SEED),
            "num_ctx" => int(v).is_some_and(|f| (1.0..=MAX_NUM_CTX).contains(&f)),
            "num_predict" => int(v).is_some_and(|f| f >= 1.0 || f == -1.0 || f == -2.0),
            "stop" => {
                let l = match v {
                    Value::String(s) => vec![Value::String(s.clone())],
                    Value::Array(l) => l.clone(),
                    _ => return Some("invalid stop".into()),
                };
                if l.len() > MAX_STOPS
                    || !l
                        .iter()
                        .all(|x| x.as_str().is_some_and(|s| s.len() <= MAX_STOP_BYTES))
                {
                    return Some("invalid stop".into());
                }
                *v = Value::Array(l);
                true
            }
            _ => true,
        };
        // Integral options are sent as JSON integers (5.0 becomes 5), as the Go gateway's encoder does.
        if ok && k != "temperature" && k != "top_p" && k != "stop" {
            if let Some(f) = int(v) {
                *v = json!(f as i64);
            }
        }
        if !ok {
            return Some(match k.as_str() {
                "temperature" => "temperature must be a number from 0 to 2".into(),
                "top_p" => "top_p must be a number from 0 to 1".into(),
                "top_k" => "top_k must be an integer from 0 to 1000".into(),
                "seed" => "seed must be an integer".into(),
                "num_ctx" => format!("num_ctx must be an integer from 1 to {MAX_NUM_CTX}"),
                _ => "max_tokens / num_predict must be a positive integer".into(),
            });
        }
    }
    None
}

/// Set num_predict to cap when absent or "no limit" (-1, -2), and lower a larger value to cap (CWE-770).
/// A cap below 1 (a Config built without validation) falls back to 4096: still bounded (fail closed).
pub fn cap_output(o: &mut Map<String, Value>, cap: i64) {
    let cap = if cap >= 1 { cap } else { DEFAULT_MAX_OUTPUT };
    let keep = o
        .get("num_predict")
        .and_then(int)
        .is_some_and(|f| f >= 1.0 && f <= cap as f64);
    if !keep {
        o.insert("num_predict".into(), json!(cap));
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn obj(v: Value) -> Map<String, Value> {
        v.as_object().cloned().unwrap()
    }

    #[test]
    fn check_options_accepts_and_refuses() {
        for v in [
            json!({}),
            json!({"temperature": 0}),
            json!({"temperature": 2}),
            json!({"top_p": 1}),
            json!({"top_k": 40}),
            json!({"seed": -7}),
            json!({"num_ctx": 131072}),
            json!({"num_predict": 1}),
            json!({"num_predict": -1}),
            json!({"num_predict": -2}),
            json!({"num_predict": 5.0}),
            json!({"stop": "x"}),
            json!({"stop": ["a", "b"]}),
            json!({"temperature": null}),
        ] {
            assert_eq!(check_options(&mut obj(v.clone())), None, "{v}");
        }
        for v in [
            json!({"temperature": 2.5}),
            json!({"temperature": "1"}),
            json!({"top_p": 1.5}),
            json!({"top_k": 1.5}),
            json!({"top_k": 5000}),
            json!({"seed": 0.5}),
            json!({"seed": "1"}),
            json!({"seed": 1e300}),
            json!({"num_ctx": 0}),
            json!({"num_ctx": 1e9}),
            json!({"num_predict": 0}),
            json!({"num_predict": -3}),
            json!({"num_predict": 2.5}),
            json!({"num_predict": "100"}),
            json!({"stop": vec!["s"; 17]}),
            json!({"stop": "x".repeat(201)}),
            json!({"stop": [1]}),
            json!({"stop": 5}),
        ] {
            assert!(check_options(&mut obj(v.clone())).is_some(), "{v}");
        }
        let mut o = obj(json!({"num_gpu": 99, "temperature": null, "stop": "x"}));
        assert_eq!(check_options(&mut o), None);
        assert_eq!(Value::Object(o), json!({"stop": ["x"]})); // SECURITY: unknown and null keys dropped
        let mut o = obj(json!({"num_predict": 5.0, "seed": -7.0}));
        assert_eq!(check_options(&mut o), None);
        assert_eq!(Value::Object(o), json!({"num_predict": 5, "seed": -7}));
    }

    #[test]
    fn cap_output_bounds_every_request() {
        for (inp, want) in [
            (None, 64),
            (Some(json!(-1)), 64),
            (Some(json!(-2)), 64),
            (Some(json!(1e15)), 64),
            (Some(json!(65)), 64),
            (Some(json!(64)), 64),
            (Some(json!(10)), 10),
            (Some(json!("10")), 64),
        ] {
            let mut o = Map::new();
            if let Some(v) = inp.clone() {
                o.insert("num_predict".into(), v);
            }
            cap_output(&mut o, 64);
            assert_eq!(o["num_predict"].as_f64(), Some(want as f64), "{inp:?}");
        }
        let mut z = Map::new();
        cap_output(&mut z, 0);
        assert_eq!(z["num_predict"], json!(4096));
    }
}
