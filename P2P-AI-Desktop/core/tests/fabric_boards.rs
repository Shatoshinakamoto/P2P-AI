//! Tests for reading the gateway's task boards (src/boards.rs, NR-11).
//!
//! Trust boundary exercised: the gateway's answer is parsed as untrusted text: names outside the allow-list and
//! tasks without an id are dropped, field names must be plain words, values are bounded and stripped of control
//! characters, counters are range-checked (CWE-20, CWE-22, CWE-117, CWE-400).

use p2p_desktop_core::admin::AdminError;
use p2p_desktop_core::boards::{board_name_ok, parse_board, parse_board_list};
use serde_json::json;

#[test]
fn a_list_is_read_into_fixed_types() {
    let body = json!({
        "boards": [
            {"name": "roadmap", "shared": true, "tasks": 3, "updated": 1_765_000_000, "last_sync": 1_765_000_100, "remote": false},
            {"name": "../keys", "shared": false, "tasks": 1},
            {"name": "Bad", "tasks": 1},
            {"name": "inbox", "tasks": -5, "updated": -1}
        ],
        "status": {"mode": "shared", "writer": "gw-1\u{1b}[31m", "syncs": 4, "refusals": 0}
    });
    let l = parse_board_list(&body.to_string()).unwrap();
    let names: Vec<_> = l.boards.iter().map(|b| b.name.as_str()).collect();
    assert_eq!(names, vec!["roadmap", "inbox"]);
    assert!(l.boards[0].shared);
    assert_eq!((l.boards[1].tasks, l.boards[1].updated), (0, 0));
    assert_eq!(l.status.mode, "shared");
    assert!(!l.status.writer.contains('\u{1b}'));
}

#[test]
fn an_unknown_mode_is_shown_as_unknown() {
    let l = parse_board_list(&json!({"boards": [], "status": {"mode": "<script>"}}).to_string())
        .unwrap();
    assert_eq!(l.status.mode, "unknown");
}

#[test]
fn a_board_keeps_only_clean_tasks() {
    let long = "x".repeat(10_000);
    let body = json!({
        "name": "roadmap", "shared": true, "updated": 10, "last_sync": 0, "remote": false, "digest": "abc",
        "tasks": [
            {"id": "readme", "title": "Write the README", "status": "doing", "assignee": "fg_1@gw-1", "notes": long},
            {"title": "no id"},
            {"id": "x", "Bad Field": "dropped", "status": "open\u{7}"}
        ]
    });
    let b = parse_board(&body.to_string()).unwrap();
    assert_eq!(b.tasks.len(), 2);
    assert_eq!(b.tasks[0]["status"], "doing");
    assert_eq!(b.tasks[0]["notes"].len(), 2000);
    assert!(!b.tasks[1].contains_key("Bad Field"));
    assert_eq!(b.tasks[1]["status"], "open");
}

#[test]
fn a_board_with_a_bad_name_or_shape_is_refused() {
    assert_eq!(
        parse_board(&json!({"name": "../x", "tasks": []}).to_string()),
        Err(AdminError::Answer)
    );
    assert_eq!(parse_board("[]"), Err(AdminError::Answer));
    assert_eq!(parse_board_list("not json"), Err(AdminError::Answer));
}

#[test]
fn board_names_follow_the_gateway_allow_list() {
    for ok in ["roadmap", "a", "team.q4_v-2", &"a".repeat(64)] {
        assert!(board_name_ok(ok), "{ok}");
    }
    for bad in [
        "",
        "-x",
        ".x",
        "A",
        "a/b",
        "..",
        "a b",
        "%2e",
        &"a".repeat(65),
    ] {
        assert!(!board_name_ok(bad), "{bad}");
    }
}
