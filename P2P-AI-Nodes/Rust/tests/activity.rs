//! Tests of the activity list (src/activity.rs, NODE-SPEC 9.1): the shared cases in spec/vectors.json "activity" (the
//! Go, Python and TypeScript nodes run the same ones: cleaning and cutting, CWE-117 and CWE-400; outcomes; metadata
//! only, CWE-200; the limit rule) and the ring's bounds. The node-level test is in tests/integration.rs.
use p2pnode::activity::{self, Activity, CAP, DEFAULT_LIMIT, WAIT};
use serde_json::{json, Value};

fn vectors() -> Value {
    let p = concat!(env!("CARGO_MANIFEST_DIR"), "/../spec/vectors.json");
    serde_json::from_str::<Value>(&std::fs::read_to_string(p).unwrap()).unwrap()["activity"].clone()
}

/// Percent-encodes a decoded query value (what a URL builder would send), so `parse_limit` sees a real query string.
fn enc(v: &str) -> String {
    v.bytes()
        .map(|b| {
            if b.is_ascii_alphanumeric() || b == b'-' {
                (b as char).to_string()
            } else {
                format!("%{b:02X}")
            }
        })
        .collect()
}

#[test]
fn text_vectors() {
    for c in vectors()["text"].as_array().unwrap() {
        let n = c["n"].as_u64().unwrap() as usize;
        assert_eq!(
            activity::clean_text(c["in"].as_str().unwrap(), n),
            c["out"].as_str().unwrap(),
            "{c}"
        );
    }
}

#[test]
fn outcome_vectors() {
    for c in vectors()["outcome"].as_array().unwrap() {
        let (o, code) =
            activity::outcome_of(c["ok"].as_bool().unwrap(), c["code"].as_str().unwrap());
        assert_eq!(
            (o, code.as_str()),
            (
                c["outcome"].as_str().unwrap(),
                c["code_out"].as_str().unwrap()
            ),
            "{c}"
        );
    }
}

#[test]
fn begin_vectors_keep_metadata_only() {
    for c in vectors()["begin"].as_array().unwrap() {
        let a = Activity::new();
        a.begin("c", c["type"].as_str().unwrap(), &c["body"]);
        a.end("c", true, "");
        let (got, total) = a.list(1);
        assert_eq!(total, 1);
        let e = got[0].as_object().unwrap();
        let mut kept = serde_json::Map::new();
        for k in ["command", "tool", "path", "workspace", "model"] {
            if let Some(v) = e.get(k) {
                kept.insert(k.into(), v.clone());
            }
        }
        assert_eq!(Value::Object(kept), c["entry"], "{}", c["type"]);
        // SECURITY: nothing beyond the listed metadata (CWE-200).
        for k in e.keys() {
            assert!(
                [
                    "time",
                    "command",
                    "tool",
                    "path",
                    "workspace",
                    "model",
                    "outcome",
                    "code",
                    "ms"
                ]
                .contains(&k.as_str()),
                "{k}"
            );
        }
    }
}

#[test]
fn limit_vectors() {
    let a = Activity::new();
    for i in 0..600 {
        a.begin(&i.to_string(), "health_check", &Value::Null);
        a.end(&i.to_string(), true, "");
    }
    for c in vectors()["limit"].as_array().unwrap() {
        let q = c["q"]
            .as_str()
            .map(|v| format!("limit={}", enc(v)))
            .unwrap_or_default();
        let (got, total) = a.list(activity::parse_limit(&q));
        assert_eq!(got.len() as u64, c["count"].as_u64().unwrap(), "{c}");
        assert_eq!(total, 600);
    }
    assert_eq!(
        activity::parse_limit(&format!("limit={}", "9".repeat(5000))),
        DEFAULT_LIMIT as i64
    );
    assert_eq!(activity::parse_limit("x=1&limit=7&limit=9"), 7);
    assert_eq!(activity::parse_limit("limit=%"), DEFAULT_LIMIT as i64);
}

#[test]
fn ring_order_outcomes_and_bounds() {
    let a = Activity::new();
    a.begin("c1", "health_check", &Value::Null);
    a.end("c1", true, "");
    a.begin("c2", "run_inference", &json!({}));
    a.end("c2", false, "resource_exhausted");
    a.begin("c3", "run_inference", &json!({}));
    a.end("c3", false, "internal");
    a.begin("c4", "run_job", &json!({}));
    a.settle("c4");
    a.end("nobody-began-this", true, "");
    a.begin("", "health_check", &Value::Null);
    let (got, total) = a.list(10);
    assert_eq!(total, 4);
    let o: Vec<_> = got.iter().map(|e| e["outcome"].as_str().unwrap()).collect();
    assert_eq!(o, ["forwarded", "failed", "refused", "ok"]);
    let b = Activity::new();
    for i in 0..WAIT + 5 {
        b.begin(&format!("w{i}"), "run_job", &json!({}));
    }
    let (got, total) = b.list(500);
    assert_eq!((got.len(), total), (5, 5));
    assert!(got.iter().all(|e| e["outcome"] == "forwarded"));
    let c = Activity::new();
    for _ in 0..CAP + 50 {
        c.refused("unverified", "unauthenticated");
    }
    let (got, total) = c.list(500);
    assert_eq!((got.len(), total), (CAP, (CAP + 50) as u64));
}
