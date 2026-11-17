//! file_history -- the Files and history page (redesign R4, V5 "File changes";
//! docs/restructure/desktop-visibility-and-redesign.md section 2.1): what changed in each project copy this computer's
//! node holds, read from the node's file history (NODE-SPEC 9.2, Go node 2026-11-17 and later).
//!
//! Purpose: the node keeps, per project copy, every file a workspace tool created, changed, moved or deleted, folders
//! made, snapshot restores and copy refreshes, with sizes and line counts. The app asks the node container's loopback
//! status server with `docker compose -p p2p-volunteer exec -T p2p-node wget -q -T 5 -O - URL`, where URL is one of:
//!
//! * `http://127.0.0.1:8081/changes` -- the copies with a history ([`parse_copies`]);
//! * `http://127.0.0.1:8081/changes?workspace=<id>&limit=500` -- one copy's changes, newest first ([`parse_changes`]).
//!
//! Inputs and trust boundaries: the workspace id comes from the webview, so it must match the copy id pattern
//! `prj-<32 lowercase hex>` before it is put in the URL (CWE-20, CWE-88: nothing else can reach wget). The answers come
//! from the node; paths were written by a model, so every string is cut and stripped of control characters, `kind` and
//! `source` are allow-listed, numbers are clamped and lists capped (CWE-117, CWE-400). The view renders all of it as
//! text (CWE-79). The node keeps metadata only, never file contents (NODE-SPEC 9.2, CWE-200).
//! Security: argument arrays only, never a shell string (CWE-78); our Compose project and its node service only
//! (NIST AC-6); read-only GETs bounded by wget's 5 s timeout.
//! Dependencies: serde and serde_json (already in the crate); helpers from [`crate::observe`].

use crate::node_local::NODE_SERVICE;
use crate::observe::{b, f, list, s};
use serde::Serialize;
use serde_json::Value;

const CHANGES_URL: &str = "http://127.0.0.1:8081/changes";
/// Most changes asked for and kept from one answer, and most copies listed (CWE-400).
const MAX_CHANGES: usize = 500;
const MAX_COPIES: usize = 1000;
/// The kinds NODE-SPEC 9.2 defines; anything else is shown as "other".
const KINDS: [&str; 7] = [
    "created", "changed", "deleted", "moved", "mkdir", "restored", "synced",
];

/// True for a project copy id: `prj-` and 32 lowercase hex characters.
pub fn copy_id_ok(id: &str) -> bool {
    id.len() == 36
        && id.starts_with("prj-")
        && id[4..]
            .bytes()
            .all(|c| c.is_ascii_digit() || (b'a'..=b'f').contains(&c))
}

/// The arguments after `docker compose -p p2p-volunteer` that ask the node for its copies (None) or one copy's
/// changes. None when the id is not a copy id. SECURITY: the only variable part is a pattern-checked id (CWE-88).
pub fn changes_args(workspace: Option<&str>) -> Option<Vec<String>> {
    let url = match workspace {
        None => CHANGES_URL.to_string(),
        Some(id) if copy_id_ok(id) => format!("{CHANGES_URL}?workspace={id}&limit={MAX_CHANGES}"),
        Some(_) => return None,
    };
    Some(
        [
            "exec",
            "-T",
            NODE_SERVICE,
            "wget",
            "-q",
            "-T",
            "5",
            "-O",
            "-",
            &url,
        ]
        .iter()
        .map(|a| a.to_string())
        .collect(),
    )
}

/// One project copy with a history.
#[derive(Debug, Clone, Serialize, PartialEq)]
pub struct CopyRow {
    pub workspace: String,
    /// Unix seconds of its last change.
    pub last_time: i64,
    /// Size of its history file in bytes.
    pub bytes: f64,
}

/// One change in a copy (NODE-SPEC 9.2).
#[derive(Debug, Clone, Serialize, PartialEq, Default)]
pub struct ChangeRow {
    pub time: i64,
    /// created | changed | deleted | moved | mkdir | restored | synced | other
    pub kind: String,
    pub path: String,
    pub from: String,
    pub dir: bool,
    pub bytes_before: f64,
    pub bytes_after: f64,
    pub added: f64,
    pub removed: f64,
    /// added and removed are known.
    pub lines: bool,
    pub files: f64,
    pub version: f64,
    /// tool | sync | other
    pub source: String,
    pub tool: String,
}

/// What the page shows: the copies, the changes of the one asked for, or why it could not be read.
#[derive(Debug, Clone, Serialize, PartialEq, Default)]
pub struct FileHistory {
    pub copies: Vec<CopyRow>,
    pub workspace: String,
    pub changes: Vec<ChangeRow>,
    pub error: String,
}

fn is_list(v: &Value) -> bool {
    v.get("object").and_then(Value::as_str) == Some("list")
        && v.get("data").is_some_and(Value::is_array)
}

/// Parses `GET /changes`. None when the answer is not the node's list.
pub fn parse_copies(body: &str) -> Option<Vec<CopyRow>> {
    let v: Value = serde_json::from_str(body).ok()?;
    if !is_list(&v) {
        return None;
    }
    Some(
        list(&v, "data")
            .filter_map(|e| {
                let id = s(e, "workspace", 40);
                // SECURITY: only ids the page may ask about again (CWE-20).
                copy_id_ok(&id).then(|| CopyRow {
                    workspace: id,
                    last_time: f(e, "last_time").clamp(0.0, 1e11) as i64,
                    bytes: f(e, "bytes").max(0.0),
                })
            })
            .take(MAX_COPIES)
            .collect(),
    )
}

/// Parses `GET /changes?workspace=<id>`. None when the answer is not the node's list.
pub fn parse_changes(body: &str) -> Option<Vec<ChangeRow>> {
    let v: Value = serde_json::from_str(body).ok()?;
    if !is_list(&v) {
        return None;
    }
    let num = |e: &Value, k: &str| f(e, k).clamp(0.0, 1e15);
    Some(
        list(&v, "data")
            .take(MAX_CHANGES)
            .map(|e| {
                let kind = s(e, "kind", 16);
                let source = s(e, "source", 8);
                ChangeRow {
                    time: f(e, "time").clamp(0.0, 1e11) as i64,
                    // SECURITY: allow-lists, so the view maps them to fixed badge tones (CWE-20).
                    kind: if KINDS.contains(&kind.as_str()) {
                        kind
                    } else {
                        "other".into()
                    },
                    path: s(e, "path", 512),
                    from: s(e, "from", 512),
                    dir: b(e, "dir"),
                    bytes_before: num(e, "bytes_before"),
                    bytes_after: num(e, "bytes_after"),
                    added: num(e, "added"),
                    removed: num(e, "removed"),
                    lines: b(e, "lines"),
                    files: num(e, "files"),
                    version: num(e, "version"),
                    source: if source == "tool" || source == "sync" {
                        source
                    } else {
                        "other".into()
                    },
                    tool: s(e, "tool", 64),
                }
            })
            .collect(),
    )
}

#[cfg(test)]
mod tests {
    use super::*;

    const ID: &str = "prj-0123456789abcdef0123456789abcdef";

    #[test]
    fn ids_and_arguments_are_fixed_or_pattern_checked() {
        assert!(copy_id_ok(ID));
        for bad in [
            "",
            "prj-",
            "prj-0123456789ABCDEF0123456789abcdef",
            "prj-0123456789abcdef0123456789abcde",
            "prj-0123456789abcdef0123456789abcdef&limit=9",
            "../prj-0123456789abcdef0123456789abcd",
            "ws-1",
        ] {
            assert!(!copy_id_ok(bad), "{bad}");
            assert_eq!(changes_args(Some(bad)), None, "{bad}");
        }
        let a = changes_args(None).unwrap();
        assert_eq!(a[2], "p2p-node");
        assert_eq!(a.last().unwrap(), "http://127.0.0.1:8081/changes");
        let a = changes_args(Some(ID)).unwrap();
        assert_eq!(
            a.last().unwrap(),
            &format!("http://127.0.0.1:8081/changes?workspace={ID}&limit=500")
        );
    }

    #[test]
    fn copies_keep_only_copy_ids() {
        let body = format!(
            r#"{{"object":"list","data":[{{"workspace":"{ID}","last_time":1794900000,"bytes":420}},{{"workspace":"../x","last_time":1}}]}}"#
        );
        let c = parse_copies(&body).unwrap();
        assert_eq!(c.len(), 1);
        assert_eq!((c[0].workspace.as_str(), c[0].last_time), (ID, 1794900000));
        assert_eq!(parse_copies("{\"error\":\"x\"}"), None);
        assert_eq!(parse_copies("not json"), None);
    }

    #[test]
    fn changes_are_allow_listed_cleaned_and_clamped() {
        let body = r#"{"object":"list","workspace":"x","data":[
            {"time":1794900100,"kind":"changed","path":"src/<b>x</b>\u001b.go","bytes_before":30,"bytes_after":58,"added":1,"removed":1,"lines":true,"source":"tool","tool":"write_file"},
            {"time":1794900000,"kind":"moved","from":"a.go","path":"b.go","source":"tool"},
            {"time":1794899990,"kind":"synced","files":12,"version":3,"source":"sync"},
            {"time":-5,"kind":"rm -rf","source":"shell","added":-3,"bytes_after":1e30}]}"#;
        let c = parse_changes(body).unwrap();
        assert_eq!(c.len(), 4);
        assert_eq!(c[0].path, "src/<b>x</b>.go");
        assert!(c[0].lines && c[0].added == 1.0 && c[0].tool == "write_file");
        assert_eq!((c[1].from.as_str(), c[1].path.as_str()), ("a.go", "b.go"));
        assert_eq!(
            (c[2].files, c[2].version, c[2].source.as_str()),
            (12.0, 3.0, "sync")
        );
        assert_eq!(
            (c[3].kind.as_str(), c[3].source.as_str()),
            ("other", "other")
        );
        assert_eq!((c[3].time, c[3].added, c[3].bytes_after), (0, 0.0, 1e15));
        assert_eq!(parse_changes("{\"object\":\"list\"}"), None);
    }
}
