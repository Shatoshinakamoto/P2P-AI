//! Tests for reading a Dev-Orchestrator's slot board (src/orch.rs, ADR-039 M4).
//!
//! Trust boundary exercised: the gateway's answer is parsed as untrusted text: malformed entries are dropped, strings
//! are bounded and stripped of control characters, counters and sizes are range-checked (CWE-20, CWE-117, CWE-400).

use p2p_desktop_core::admin::AdminError;
use p2p_desktop_core::orch::parse_slot_board;
use serde_json::json;

fn board() -> serde_json::Value {
    let id = "a".repeat(40);
    json!({
        "caps": {"big_nexus": 10, "big_ollama": 5, "medium_nexus": 20, "medium_ollama": 10, "small_nexus": 40,
                 "small_ollama": 20, "tools": 12, "tools_per_os": 3},
        "used": {"small_ollama": 1, "tools": 1, "tools_linux": 1},
        "open_slots": {"small_ollama": 19, "tools_linux": 2, "swarm_big": 5},
        "nodes": [{"peer_id": id, "node_name_claimed": "helper-1", "state": "measuring", "pool": "small_ollama",
                   "tools": ["linux"], "claimed_pool": "small_ollama", "claimed_params_b": 7.6,
                   "claimed_tools": ["linux"], "measured_params_b": 0, "since": "2026-12-07T04:00:00Z",
                   "last_work": "2026-12-07T04:00:00Z"}],
        "recent": [{"at": "2026-12-07T04:01:00Z", "peer_id": "b".repeat(40), "reason": "pool full, standby list full"}],
        "blocked_keys": 1,
        "blocked": [{"peer_id": "d".repeat(40), "reason": "blocked: the model measures small but the node claimed big",
                     "at": "2026-12-07T04:02:00Z", "until": ""}]
    })
}

#[test]
fn a_board_is_read_into_fixed_types() {
    let b = parse_slot_board(&board().to_string()).unwrap();
    assert_eq!(b.caps["big_ollama"], 5);
    assert_eq!(b.used["tools_linux"], 1);
    assert_eq!(b.open_slots["small_ollama"], 19);
    assert_eq!(b.nodes.len(), 1);
    let n = &b.nodes[0];
    assert_eq!(
        (n.state.as_str(), n.pool.as_str()),
        ("measuring", "small_ollama")
    );
    assert_eq!(n.tools, vec!["linux".to_string()]);
    assert_eq!(n.claimed_params_b, 7.6);
    assert_eq!(b.recent[0].reason, "pool full, standby list full");
    assert_eq!(b.blocked_keys, 1);
    assert_eq!(b.blocked.len(), 1);
    assert_eq!(
        (b.blocked[0].peer_id.as_str(), b.blocked[0].until.as_str()),
        (&*"d".repeat(40), "")
    );
}

#[test]
fn hostile_blocked_entries_are_cut_down() {
    let mut v = board();
    v["blocked"] = json!([
        {"peer_id": "not-a-peer", "reason": "dropped"},
        {"peer_id": "e".repeat(40), "reason": format!("x\n\u{1b}[2J{}", "y".repeat(500)), "at": "a".repeat(100)}
    ]);
    let b = parse_slot_board(&v.to_string()).unwrap();
    assert_eq!(b.blocked.len(), 1, "a malformed peer id is dropped");
    let x = &b.blocked[0];
    assert!(x.reason.chars().count() <= 200 && !x.reason.chars().any(|c| c.is_control()));
    assert!(x.at.len() <= 40);
    // An older gateway without the list still parses.
    let mut old = board();
    old.as_object_mut().unwrap().remove("blocked");
    assert!(parse_slot_board(&old.to_string())
        .unwrap()
        .blocked
        .is_empty());
}

#[test]
fn hostile_answers_are_cut_down() {
    let mut v = board();
    let id = "c".repeat(40);
    v["nodes"] = json!([
        {"peer_id": "not-a-peer", "state": "held"},
        {"peer_id": id, "node_name_claimed": format!("evil\n\u{1b}[31m{}", "x".repeat(500)), "state": "owner",
         "claimed_params_b": 1e300, "measured_params_b": -4.0, "tools": ["linux", "windows", "mac", "universal",
         "a", "b", "c", "d", "e", "f"]}
    ]);
    v["caps"]["Evil Key"] = json!(3);
    v["used"]["tools"] = json!(-1);
    v["recent"] = json!([{"at": "x", "peer_id": "short", "reason": "dropped"}]);
    v["blocked_keys"] = json!(-5);
    let b = parse_slot_board(&v.to_string()).unwrap();
    assert_eq!(b.nodes.len(), 1, "a malformed peer id is dropped");
    let n = &b.nodes[0];
    assert!(!n.node_name_claimed.chars().any(char::is_control));
    assert!(n.node_name_claimed.chars().count() <= 80);
    assert_eq!(n.state, "unknown", "states are allow-listed");
    assert_eq!((n.claimed_params_b, n.measured_params_b), (0.0, 0.0));
    assert_eq!(n.tools.len(), 8);
    assert!(!b.caps.contains_key("Evil Key"));
    assert!(!b.used.contains_key("tools"));
    assert!(b.recent.is_empty());
    assert_eq!(b.blocked_keys, 0);
    // Not the board's shape at all.
    assert_eq!(parse_slot_board("[1,2]").unwrap_err(), AdminError::Answer);
    assert_eq!(
        parse_slot_board("{\"nodes\": 3}").unwrap_err(),
        AdminError::Answer
    );
}
