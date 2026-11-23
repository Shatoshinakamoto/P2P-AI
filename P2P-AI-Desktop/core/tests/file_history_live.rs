//! Live check of the Files and history page's parsers (src/file_history.rs) on answers captured from a real
//! volunteer node, ignored by default.
//!
//! Purpose: unit tests use hand-written JSON; this proves `parse_copies` and `parse_changes` read what a real Go
//! node's `/changes` route answers after a real agent run changed project files. Capture the files on a machine with
//! a running setup (the commands are the ones the app runs; see the HistoryTest run that used this file), then:
//!
//! ```text
//! P2P_LIVE_FILES_DIR=/path/to/captured cargo test --test file_history_live -- --ignored --nocapture
//! ```
//!
//! The folder holds `copies.json` (`GET /changes`) and `changes.json` (`GET /changes?workspace=<id>&limit=500`).
//! Security: reads only that folder; prints kinds, paths, line counts and tools, never a secret (the node keeps none
//! in its history: metadata only, NODE-SPEC 9.2).

use p2p_desktop_core::file_history::{copy_id_ok, parse_changes, parse_copies};
use std::path::PathBuf;

#[test]
#[ignore = "needs answers captured from a real node: P2P_LIVE_FILES_DIR"]
fn real_node_history_parses() {
    let Some(dir) = std::env::var("P2P_LIVE_FILES_DIR").ok().map(PathBuf::from) else {
        eprintln!("P2P_LIVE_FILES_DIR is not set; nothing checked");
        return;
    };
    let copies = std::fs::read_to_string(dir.join("copies.json")).expect("copies.json");
    let copies = parse_copies(&copies).expect("the node's copy list parses");
    for c in &copies {
        println!(
            "copy {} last_time={} bytes={}",
            c.workspace, c.last_time, c.bytes
        );
    }
    assert!(!copies.is_empty(), "the copy the run changed is listed");
    assert!(copies
        .iter()
        .all(|c| copy_id_ok(&c.workspace) && c.last_time > 0));
    let body = std::fs::read_to_string(dir.join("changes.json")).expect("changes.json");
    let rows = parse_changes(&body).expect("the copy's changes parse");
    for r in &rows {
        println!(
            "{} {:<8} {:<24} from={:<12} dir={} lines={} +{} -{} bytes {}->{} files={} version={} source={} tool={}",
            r.time, r.kind, r.path, r.from, r.dir, r.lines, r.added, r.removed, r.bytes_before, r.bytes_after,
            r.files, r.version, r.source, r.tool
        );
    }
    // A real copy starts with the gateway's copy, then the agent's and the direct tool calls' changes.
    let has = |k: &str| rows.iter().any(|r| r.kind == k);
    for k in ["synced", "created", "changed", "mkdir", "moved", "deleted"] {
        assert!(has(k), "a {k} entry was read");
    }
    assert!(
        rows.iter()
            .all(|r| r.kind != "other" && r.source != "other"),
        "every kind and source is a known one"
    );
    assert!(
        rows.windows(2).all(|w| w[0].time >= w[1].time),
        "newest first"
    );
    assert!(
        rows.iter()
            .any(|r| r.kind == "changed" && r.lines && r.added > 0.0),
        "a changed text file has its lines counted"
    );
    assert!(
        rows.iter()
            .filter(|r| r.source == "tool")
            .all(|r| !r.tool.is_empty()),
        "every tool entry names its tool"
    );
}
