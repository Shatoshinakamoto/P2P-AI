//! Tests of the job log lines (src/joblog.rs, NODE-SPEC 12): the shared `job_log` vectors (which gateway request ids
//! are kept, CWE-117/CWE-113), ids and outcomes only (CWE-532), and a forged newline cannot start a fake line.
use p2pnode::joblog::{accepted_line, ended_line, gateway_request_id};
use serde_json::{json, Value};

fn vectors() -> Value {
    let p = concat!(env!("CARGO_MANIFEST_DIR"), "/../spec/vectors.json");
    serde_json::from_str::<Value>(&std::fs::read_to_string(p).unwrap()).unwrap()["job_log"].clone()
}

#[test]
fn gateway_request_id_vectors() {
    for c in vectors()["gateway_request_id"].as_array().unwrap() {
        assert_eq!(
            gateway_request_id(Some(&c[0])),
            c[1].as_str().unwrap(),
            "{c}"
        );
    }
    assert_eq!(gateway_request_id(None), "");
}

#[test]
fn lines_hold_ids_and_outcomes_only() {
    let lines = [
        accepted_line(
            "j1",
            &json!({"gateway_request_id": "req-0123456789abcdef", "messages": "SECRET PROMPT"}),
        ),
        accepted_line("j2\nFAKE", &json!({"gateway_request_id": "bad id\n"})),
        ended_line("j1", &json!({"type": "completed", "tokens": 3})),
        ended_line(
            "j2",
            &json!({"type": "error", "error": {"code": "resource_exhausted\nX", "message": "SECRET"}}),
        ),
        ended_line("j3", &json!({"type": "error"})),
    ];
    assert_eq!(
        lines,
        [
            "job j1 accepted (gateway request req-0123456789abcdef)",
            "job j2FAKE accepted (gateway request -)",
            "job j1 ended: completed",
            "job j2 ended: error resource_exhaustedX",
            "job j3 ended: error unknown",
        ]
    );
    assert!(!lines.join("\n").contains("SECRET"));
}
