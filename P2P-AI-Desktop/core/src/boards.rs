//! boards -- the gateway's shared task boards (NR-11 sync fabric), read-only, for the desktop app's Gateway view
//! (docs/features/sync-fabric.md, docs/features/desktop-boards-page.md).
//!
//! Purpose: with `GATEWAY_FABRIC_BOARDS=local|shared`, a gateway keeps CRDT task boards that Dev-Orchestrators and
//! foreman grants claim work from. This module reads them through the gateway's admin API on this machine:
//! `GET /v1/admin/fabric/boards` (the list and the sync status) and `GET /v1/admin/fabric/boards/{name}` (one board's
//! live tasks), into fixed types the view shows. Editing stays on the API: the view does not change boards.
//!
//! Inputs and trust boundaries: the gateway's answer (our own stack, parsed as untrusted text into fixed types,
//! size-capped by [`crate::admin`]). Board text can come from other gateways over the federation link and from
//! models' foreman grants: every string is cut to a bounded length with control characters removed, lists are
//! bounded, and the view renders it as text only (CWE-79, CWE-117, CWE-400, OWASP LLM01). A board name is checked
//! against the gateway's own allow-list before it is put in a request path (CWE-22, CWE-20).
//! Security: calls go through [`crate::admin::Admin`], so TLS to the stack's own CA only, no proxy, and the admin key
//! only in the Authorization header (NIST SC-8, CWE-295, CWE-522); errors never carry the body (CWE-209).
//! Dependencies: serde / serde_json (already used by the crate).

use crate::admin::{Admin, AdminError};
use serde::{Deserialize, Serialize};
use std::collections::BTreeMap;

/// Most boards kept from one list (the gateway allows 64).
const MAX_BOARDS: usize = 64;
/// Most tasks kept from one board (the gateway allows 4,096).
const MAX_TASKS: usize = 4096;
/// Most fields kept per task (the gateway allows 32).
const MAX_FIELDS: usize = 32;
/// Most characters kept from one field value (the gateway allows 8 KiB).
const MAX_VALUE: usize = 2000;

/// One board in the list.
#[derive(Debug, Clone, Default, PartialEq, Deserialize, Serialize)]
#[serde(default)]
pub struct BoardSummary {
    pub name: String,
    /// The board travels over the federation link.
    pub shared: bool,
    pub tasks: i64,
    /// Unix seconds of the last change and of the last federation exchange (0 = never).
    pub updated: i64,
    pub last_sync: i64,
    /// On a hub: created by a member's push.
    pub remote: bool,
}

/// The boards switch and sync counters.
#[derive(Debug, Clone, Default, PartialEq, Deserialize, Serialize)]
#[serde(default)]
pub struct BoardStatus {
    /// `local` or `shared` (the gateway answers 404 while boards are off).
    pub mode: String,
    /// This gateway's writer id on the boards.
    pub writer: String,
    pub syncs: i64,
    pub refusals: i64,
}

/// The board list.
#[derive(Debug, Clone, Default, PartialEq, Deserialize, Serialize)]
#[serde(default)]
pub struct BoardList {
    pub boards: Vec<BoardSummary>,
    pub status: BoardStatus,
}

/// One board with its live tasks. Each task is a map of field name to value; `id` is always present.
#[derive(Debug, Clone, Default, PartialEq, Deserialize, Serialize)]
#[serde(default)]
pub struct Board {
    pub name: String,
    pub shared: bool,
    pub updated: i64,
    pub last_sync: i64,
    pub remote: bool,
    pub digest: String,
    pub tasks: Vec<BTreeMap<String, String>>,
}

/// Keeps at most `max` characters of `s`, without control characters. SECURITY: CWE-117, CWE-400.
fn clean(s: &str, max: usize) -> String {
    s.chars().filter(|c| !c.is_control()).take(max).collect()
}

/// The gateway's board-name allow-list: `^[a-z0-9][a-z0-9._-]{0,63}$` (fabric_boards.go boardNameRe).
pub fn board_name_ok(name: &str) -> bool {
    let b = name.as_bytes();
    !b.is_empty()
        && b.len() <= 64
        && (b[0].is_ascii_lowercase() || b[0].is_ascii_digit())
        && b.iter().all(|c| {
            c.is_ascii_lowercase() || c.is_ascii_digit() || matches!(c, b'.' | b'_' | b'-')
        })
}

/// A field name is kept only in the gateway's own shape: short lowercase words.
fn field_ok(name: &str) -> bool {
    !name.is_empty()
        && name.len() <= 32
        && name
            .bytes()
            .all(|c| c.is_ascii_lowercase() || c.is_ascii_digit() || c == b'_')
}

/// A non-negative unix time or counter, else 0.
fn clamp(v: i64) -> i64 {
    v.clamp(0, 1 << 40)
}

/// Parses the board list and keeps only well-formed, bounded entries.
///
/// * `body` -- the answer of `GET /v1/admin/fabric/boards`.
///
/// Errors: [`AdminError::Answer`] when the body is not the list's JSON shape.
/// Security: names outside the allow-list are dropped (CWE-20); see the module notes.
pub fn parse_board_list(body: &str) -> Result<BoardList, AdminError> {
    let mut l: BoardList = serde_json::from_str(body).map_err(|_| AdminError::Answer)?;
    l.boards.retain(|b| board_name_ok(&b.name));
    l.boards.truncate(MAX_BOARDS);
    for b in &mut l.boards {
        b.tasks = b.tasks.clamp(0, MAX_TASKS as i64);
        b.updated = clamp(b.updated);
        b.last_sync = clamp(b.last_sync);
    }
    l.status.mode = match l.status.mode.as_str() {
        "local" | "shared" => l.status.mode.clone(),
        _ => "unknown".into(),
    };
    l.status.writer = clean(&l.status.writer, 64);
    l.status.syncs = clamp(l.status.syncs);
    l.status.refusals = clamp(l.status.refusals);
    Ok(l)
}

/// Parses one board and keeps only well-formed, bounded tasks.
///
/// * `body` -- the answer of `GET /v1/admin/fabric/boards/{name}`.
///
/// Errors: [`AdminError::Answer`] when the body is not a board or its name is outside the allow-list.
/// Security: a task without an id is dropped; field names must be plain words; values are cut (CWE-20, CWE-400).
pub fn parse_board(body: &str) -> Result<Board, AdminError> {
    let mut b: Board = serde_json::from_str(body).map_err(|_| AdminError::Answer)?;
    if !board_name_ok(&b.name) {
        return Err(AdminError::Answer);
    }
    b.digest = clean(&b.digest, 80);
    b.updated = clamp(b.updated);
    b.last_sync = clamp(b.last_sync);
    b.tasks
        .retain(|t| t.get("id").is_some_and(|id| !id.is_empty()));
    b.tasks.truncate(MAX_TASKS);
    for t in &mut b.tasks {
        t.retain(|k, _| field_ok(k));
        while t.len() > MAX_FIELDS {
            // Keep id; drop the last other field until the bound holds.
            let last = t
                .keys()
                .rev()
                .find(|k| k.as_str() != "id")
                .cloned()
                .unwrap_or_default();
            t.remove(&last);
        }
        for v in t.values_mut() {
            *v = clean(v, MAX_VALUE);
        }
    }
    Ok(b)
}

impl Admin {
    /// Reads the gateway's board list. Boards off: 404 ([`AdminError::Status`]).
    pub fn fabric_boards(&self) -> Result<BoardList, AdminError> {
        parse_board_list(&self.send("GET", "/v1/admin/fabric/boards", None)?)
    }

    /// Reads one board. The name must pass [`board_name_ok`] before it is put in the path.
    ///
    /// Errors: [`AdminError::Answer`] for a name outside the allow-list (no request is made).
    pub fn fabric_board(&self, name: &str) -> Result<Board, AdminError> {
        // SECURITY: allow-listed name only, so no '/', '..' or encoded segment reaches the path (CWE-22, CWE-20).
        if !board_name_ok(name) {
            return Err(AdminError::Answer);
        }
        parse_board(&self.send("GET", &format!("/v1/admin/fabric/boards/{name}"), None)?)
    }
}
