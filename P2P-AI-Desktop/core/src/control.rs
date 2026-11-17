//! control -- admin actions ported from the website's admin pages into the desktop app (redesign R2b, step 1;
//! docs/restructure/desktop-visibility-and-redesign.md section 5.5).
//!
//! Purpose: an operator can act on the gateway from the app, not only look at it. Step 1 has two actions that the
//! gateway already offers:
//!
//! | Call | Route | What it does |
//! |---|---|---|
//! | [`rebalance`] | `POST /v1/admin/rebalance` | re-evaluates which cluster each node belongs to (by its VRAM) and prunes nodes with no heartbeat for ten timeouts; answers the nodes that moved |
//! | [`set_node_state`] | `POST /v1/admin/nodes/state` | drain (no new work), quarantine (no work at all) or ready (both cleared) for one node |
//!
//! Inputs and trust boundaries: the node name and state come from the webview (untrusted) and are checked here with
//! the gateway's own allow-lists before anything is sent (CWE-20); the gateway checks them again. The answers hold
//! node names chosen by node operators: cut, stripped of control characters and capped before the webview sees them
//! (CWE-117, CWE-400).
//! Security: every call goes through [`Admin`], so the admin key stays in Rust and the TLS rules of `admin.rs` apply
//! (CWE-522, NIST SC-8). The view asks before each action (NIST AC-3); the gateway writes an audit line for both
//! (NIST AU-2). Failures return one plain message (CWE-209).
//! Dependencies: serde and serde_json only (already in the crate); helpers from [`crate::observe`].

use crate::admin::{Admin, AdminError};
use crate::observe::{list, s};
use serde::Serialize;
use serde_json::{json, Value};

/// The node states the gateway accepts (`StateDraining`, `StateQuarantined`, `StateReady` in core.go).
pub const NODE_STATES: [&str; 3] = ["draining", "quarantined", "ready"];

/// Most moved nodes kept from one rebalance answer. SECURITY: bounds the answer (CWE-400).
const MAX_MOVED: usize = 500;

/// True for a node name the gateway accepts: its `nameRe`, `^[\w .@-]{1,64}$`, where Go's `\w` is ASCII letters,
/// digits and `_`. SECURITY: checked before sending (CWE-20).
pub fn node_name_ok(n: &str) -> bool {
    (1..=64).contains(&n.len())
        && n.bytes()
            .all(|c| c.is_ascii_alphanumeric() || matches!(c, b'_' | b' ' | b'.' | b'@' | b'-'))
}

/// The request body of [`set_node_state`]. Errors name the rule, never the value (CWE-209).
pub fn node_state_body(node: &str, state: &str) -> Result<String, AdminError> {
    if !node_name_ok(node) {
        return Err(AdminError::Invalid(
            "that is not a node name the gateway knows",
        ));
    }
    if !NODE_STATES.contains(&state) {
        return Err(AdminError::Invalid(
            "the state must be draining, quarantined or ready",
        ));
    }
    Ok(json!({ "node": node, "state": state }).to_string())
}

/// One node that a rebalance moved to another cluster.
#[derive(Debug, Clone, Serialize, PartialEq)]
pub struct Moved {
    pub node: String,
    pub from: String,
    pub to: String,
}

/// Parses the rebalance answer `{"moved": [{"node", "from", "to"}]}`. Fails closed on anything else.
pub fn parse_rebalance(body: &str) -> Result<Vec<Moved>, AdminError> {
    let v: Value = serde_json::from_str(body).map_err(|_| AdminError::Answer)?;
    if !v.get("moved").is_some_and(Value::is_array) {
        return Err(AdminError::Answer);
    }
    Ok(list(&v, "moved")
        .take(MAX_MOVED)
        .map(|m| Moved {
            node: s(m, "node", 64),
            from: s(m, "from", 64),
            to: s(m, "to", 64),
        })
        .collect())
}

/// Runs a rebalance and returns the nodes that moved (often none).
pub fn rebalance(a: &Admin) -> Result<Vec<Moved>, AdminError> {
    parse_rebalance(&a.send("POST", "/v1/admin/rebalance", Some("{}".into()))?)
}

/// Sets one node's state. The node must be known to the gateway (404 otherwise, shown as the gateway's message).
pub fn set_node_state(a: &Admin, node: &str, state: &str) -> Result<(), AdminError> {
    let body = node_state_body(node, state)?;
    a.send("POST", "/v1/admin/nodes/state", Some(body))
        .map(|_| ())
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn node_names_follow_the_gateway() {
        for ok in ["gpu-box-1", "lab node.2", "a@b", "x_y"] {
            assert!(node_name_ok(ok), "{ok}");
        }
        // SECURITY: hostile names are refused before sending (CWE-20).
        for bad in ["", &"a".repeat(65), "a/b", "a\nb", "ü", "a\"b", "<i>"] {
            assert!(!node_name_ok(bad), "{bad:?}");
        }
    }

    #[test]
    fn node_state_body_allows_three_states_only() {
        assert_eq!(
            node_state_body("n1", "draining").unwrap(),
            r#"{"node":"n1","state":"draining"}"#
        );
        assert!(node_state_body("n1", "ready").is_ok());
        assert!(node_state_body("n1", "quarantined").is_ok());
        assert!(node_state_body("n1", "deleted").is_err());
        assert!(node_state_body("n1", "").is_err());
        assert!(node_state_body("bad/name", "ready").is_err());
    }

    #[test]
    fn rebalance_answer_is_bounded_and_cleaned() {
        let m =
            parse_rebalance(r#"{"moved":[{"node":"n\u001b[31m1","from":"small","to":"large"}]}"#)
                .unwrap();
        assert_eq!(m.len(), 1);
        assert!(!m[0].node.contains('\u{1b}'));
        assert_eq!(m[0].to, "large");
        assert!(parse_rebalance(r#"{"moved":[]}"#).unwrap().is_empty());
        // SECURITY: fail closed on an unexpected answer.
        assert!(parse_rebalance("{}").is_err());
        assert!(parse_rebalance("not json").is_err());
        let many = format!(
            r#"{{"moved":[{}]}}"#,
            vec![r#"{"node":"n","from":"a","to":"b"}"#; 600].join(",")
        );
        assert_eq!(parse_rebalance(&many).unwrap().len(), MAX_MOVED);
    }
}
