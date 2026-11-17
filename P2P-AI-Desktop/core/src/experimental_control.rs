//! experimental_control -- the gateway admin's controls of Autopilot, Auto Improve and idle-time self-training
//! ("auto-train"), ported from the website's experimental pages into the desktop app (redesign R2b, step 4;
//! docs/restructure/desktop-visibility-and-redesign.md section 5.5).
//!
//! Purpose: the gateway's administrator can pause, resume and stop any mission, read an Autopilot mission's
//! completion dossier, switch every mission off or on (the kill switch), and pause or resume idle evaluations. Every
//! call goes to a route the Go gateway already serves and already lets the admin key use:
//!
//! | Call | Route |
//! |---|---|
//! | [`mission_action`] | `POST /v1/missions/{id}/pause`, `/resume` or `/stop` |
//! | [`dossier`] | `GET /v1/missions/{id}/dossier` |
//! | [`set_missions_on`] | `POST /v1/admin/experimental/enable` or `/disable` (disable stops every running mission) |
//! | [`set_self_training_paused`] | `POST /v1/admin/self-training/pause` or `/resume` (admin-only, as Pheonix set) |
//!
//! Not here, on purpose: per-project switches, starting a mission, proposals and step approvals. The gateway gives
//! those to the project's owner or editor, or to the run's own key, never to the admin key (least privilege, NIST
//! AC-6); they stay with the website and TandemForge, which act with the user's own key.
//!
//! Inputs and trust boundaries: mission ids and actions come from the webview (untrusted) and are checked here
//! against the gateway's own `missionIDRe` and a fixed action list before anything is sent (CWE-20, CWE-22). Dossiers
//! hold check output that models and test runners wrote: every string is cut and stripped of control characters and
//! every list capped before the webview sees it (CWE-117, CWE-400); the view renders it as text only (CWE-79).
//! Security: the admin key stays in Rust through [`Admin`] (CWE-522); the view asks before every change (NIST AC-3);
//! the gateway logs each one (NIST AU-2). Failures return one plain message (CWE-209).
//! Dependencies: serde and serde_json only (already in the crate); helpers from [`crate::observe`].

use crate::admin::{Admin, AdminError};
use crate::observe::{b, clean, f, list, s};
use serde::Serialize;
use serde_json::Value;

/// Most checks and tasks kept from one dossier; the gateway keeps at most 8 checks and 64 tasks (CWE-400).
const MAX_CHECKS: usize = 16;
const MAX_TASKS: usize = 128;
/// Most characters of a check's output shown; the end of the output is kept, where test summaries are.
const OUTPUT_CHARS: usize = 4000;

/// True for a mission id the gateway makes: its `missionIDRe`, `^msn_[0-9a-f]{16}$`.
/// SECURITY: checked before the id goes into a route, so no path piece can reach the gateway (CWE-20, CWE-22).
pub fn mission_id_ok(id: &str) -> bool {
    id.len() == 20
        && id.starts_with("msn_")
        && id[4..]
            .bytes()
            .all(|c| c.is_ascii_digit() || (b'a'..=b'f').contains(&c))
}

/// Pauses, resumes or stops one mission. `action` is `pause`, `resume` or `stop`; anything else is refused before
/// sending. The admin key may act on every mission (the gateway's `canSee`).
///
/// Errors: `Invalid` for a bad id or action, or the gateway's plain refusal (no such mission, wrong state, missions
/// not enabled); `Unreachable` and `Status` as [`Admin::send`].
pub fn mission_action(a: &Admin, id: &str, action: &str) -> Result<(), AdminError> {
    let (path, conflict) = action_route(id, action)?;
    a.send("POST", &path, Some("{}".into()))
        .map(|_| ())
        .map_err(|e| match e {
            AdminError::Status(404) => AdminError::Invalid("the gateway has no such mission"),
            AdminError::Status(409) => AdminError::Invalid(conflict),
            other => missions_off(other),
        })
}

/// Checks one mission action and builds its route, with the plain message for the gateway's 409.
/// SECURITY: a fixed list of actions and the gateway's id pattern, so the webview cannot reach any other route
/// (CWE-20, CWE-22).
pub fn action_route(id: &str, action: &str) -> Result<(String, &'static str), AdminError> {
    let conflict = match action {
        "pause" => "the mission is not running, so it cannot be paused",
        "resume" => {
            "the mission is not paused, or every mission is switched off, so it cannot be resumed"
        }
        "stop" => "the mission has already ended",
        _ => return Err(AdminError::Invalid("unknown mission action")),
    };
    if !mission_id_ok(id) {
        return Err(AdminError::Invalid("that is not a mission id"));
    }
    Ok((format!("/v1/missions/{id}/{action}"), conflict))
}

/// What a switch of every mission did.
#[derive(Debug, Clone, Serialize, PartialEq)]
pub struct Switched {
    /// True when missions are now switched off.
    pub disabled: bool,
    /// Missions the switch stopped (only when switching off).
    pub stopped: f64,
}

/// Parses the kill switch's answer `{object: "experimental", disabled, stopped}`.
pub fn parse_switched(body: &str) -> Result<Switched, AdminError> {
    let v: Value = serde_json::from_str(body).map_err(|_| AdminError::Answer)?;
    if v.get("object").and_then(Value::as_str) != Some("experimental") {
        return Err(AdminError::Answer);
    }
    Ok(Switched {
        disabled: b(&v, "disabled"),
        stopped: f(&v, "stopped"),
    })
}

/// Switches every mission (Autopilot and Auto Improve) on or off. Off stops every running or paused mission at
/// once and refuses new ones until it is switched on again; on stops nothing and starts nothing.
pub fn set_missions_on(a: &Admin, on: bool) -> Result<Switched, AdminError> {
    let path = if on {
        "/v1/admin/experimental/enable"
    } else {
        "/v1/admin/experimental/disable"
    };
    parse_switched(
        &a.send("POST", path, Some("{}".into()))
            .map_err(missions_off)?,
    )
}

/// Pauses or resumes idle evaluations ("self-training"; no model is trained). The gateway keeps the choice across
/// restarts. SECURITY: an admin-only route (NIST AC-6), as Pheonix set: auto-train is controlled from the gateway's
/// admin side only.
pub fn set_self_training_paused(a: &Admin, paused: bool) -> Result<bool, AdminError> {
    let path = if paused {
        "/v1/admin/self-training/pause"
    } else {
        "/v1/admin/self-training/resume"
    };
    let body = a
        .send("POST", path, Some("{}".into()))
        .map_err(|e| match e {
            AdminError::Status(503) | AdminError::Status(404) => {
                AdminError::Invalid("idle evaluations are not enabled on this gateway")
            }
            other => other,
        })?;
    let v: Value = serde_json::from_str(&body).map_err(|_| AdminError::Answer)?;
    if v.get("object").and_then(Value::as_str) != Some("self_training") {
        return Err(AdminError::Answer);
    }
    Ok(b(&v, "paused"))
}

/// One acceptance check in a dossier.
#[derive(Debug, Clone, Serialize, PartialEq)]
pub struct DossierCheck {
    pub id: String,
    pub passed: bool,
    pub exit_code: f64,
    pub timed_out: bool,
    /// A fixed code when the check could not run.
    pub error: String,
    /// The end of what the check printed: other people's text, shown as text only.
    pub stdout: String,
    pub stderr: String,
    pub evidence_sha256: String,
}

/// One task of the mission's board.
#[derive(Debug, Clone, Serialize, PartialEq)]
pub struct DossierTask {
    pub title: String,
    pub state: String,
}

/// An Autopilot mission's completion record: what the checks said about which source, and what it took.
#[derive(Debug, Clone, Serialize, PartialEq)]
pub struct Dossier {
    pub mission_id: String,
    pub goal: String,
    pub completed_at: f64,
    pub project_version: f64,
    pub source_manifest_sha256: String,
    pub cycles: f64,
    pub tokens: f64,
    pub tool_calls: f64,
    pub escalations: f64,
    pub events_head_sha256: String,
    /// The one environment the checks ran on; a pass says nothing about the others.
    pub verified_on: String,
    pub not_verified_on: Vec<String>,
    pub note: String,
    pub checks: Vec<DossierCheck>,
    pub tasks: Vec<DossierTask>,
}

/// True for the invisible direction and mark characters that can make text read differently from what it holds
/// (Trojan Source, CVE-2021-42574 class). [`clean`] already drops other control characters.
fn bidi(c: char) -> bool {
    matches!(c, '\u{061c}' | '\u{200e}' | '\u{200f}' | '\u{202a}'..='\u{202e}' | '\u{2066}'..='\u{2069}')
}

/// [`s`] without direction characters. SECURITY: other people's text shows as it is (CWE-451).
fn txt(v: &Value, k: &str, n: usize) -> String {
    s(v, k, n).chars().filter(|c| !bidi(*c)).collect()
}

/// Keeps the last `n` characters of `text`, cleaned. SECURITY: bounded and free of control characters (CWE-117).
fn tail(v: &Value, k: &str, n: usize) -> String {
    let t = v.get(k).and_then(Value::as_str).unwrap_or("");
    let count = t.chars().count();
    let start = count.saturating_sub(n);
    let kept: String = t.chars().skip(start).collect();
    // Line breaks are kept so test output stays readable; clean() strips the other control characters.
    kept.split('\n')
        .map(|l| {
            clean(l, n)
                .chars()
                .filter(|c| !bidi(*c))
                .collect::<String>()
        })
        .collect::<Vec<_>>()
        .join("\n")
}

/// Parses `GET /v1/missions/{id}/dossier`.
pub fn parse_dossier(body: &str) -> Result<Dossier, AdminError> {
    let v: Value = serde_json::from_str(body).map_err(|_| AdminError::Answer)?;
    if v.get("object").and_then(Value::as_str) != Some("mission.dossier") {
        return Err(AdminError::Answer);
    }
    let d = v
        .get("dossier")
        .filter(|d| d.is_object())
        .ok_or(AdminError::Answer)?;
    Ok(Dossier {
        mission_id: s(&v, "mission_id", 40),
        goal: txt(&v, "goal", 2000),
        completed_at: f(d, "completed_at"),
        project_version: f(d, "project_version"),
        source_manifest_sha256: s(d, "source_manifest_sha256", 64),
        cycles: f(d, "cycles"),
        tokens: f(d, "tokens"),
        tool_calls: f(d, "tool_calls"),
        escalations: f(d, "escalations"),
        events_head_sha256: s(d, "events_head_sha256", 64),
        verified_on: txt(d, "verified_on", 80),
        not_verified_on: list(d, "not_verified_on")
            .take(16)
            .filter_map(Value::as_str)
            .map(|x| clean(x, 80).chars().filter(|c| !bidi(*c)).collect())
            .collect(),
        note: txt(d, "note", 2000),
        checks: list(d, "checks")
            .take(MAX_CHECKS)
            .map(|c| DossierCheck {
                id: s(c, "id", 32),
                passed: b(c, "passed"),
                exit_code: f(c, "exit_code"),
                timed_out: b(c, "timed_out"),
                error: txt(c, "error", 80),
                stdout: tail(c, "stdout", OUTPUT_CHARS),
                stderr: tail(c, "stderr", OUTPUT_CHARS),
                evidence_sha256: s(c, "evidence_sha256", 64),
            })
            .collect(),
        tasks: list(d, "tasks")
            .take(MAX_TASKS)
            .map(|t| DossierTask {
                title: txt(t, "title", 300),
                state: s(t, "state", 16),
            })
            .collect(),
    })
}

/// Reads an Autopilot mission's completion dossier. There is none until its checks have passed.
pub fn dossier(a: &Admin, id: &str) -> Result<Dossier, AdminError> {
    if !mission_id_ok(id) {
        return Err(AdminError::Invalid("that is not a mission id"));
    }
    let body = a
        .send("GET", &format!("/v1/missions/{id}/dossier"), None)
        .map_err(|e| match e {
            AdminError::Status(404) => {
                AdminError::Invalid("this mission has no completion dossier yet")
            }
            other => missions_off(other),
        })?;
    parse_dossier(&body)
}

/// Maps the gateway's 503 to a plain sentence: missions are not enabled at all (an operator setting).
fn missions_off(e: AdminError) -> AdminError {
    match e {
        AdminError::Status(503) => AdminError::Invalid(
            "missions are not enabled on this gateway; turn them on with the experimental options in Setup",
        ),
        other => other,
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn mission_ids_follow_the_gateway() {
        assert!(mission_id_ok("msn_0123456789abcdef"));
        // SECURITY: refused before sending (CWE-20); no path piece reaches the route (CWE-22).
        for bad in [
            "",
            "msn_0123456789ABCDEF",
            "msn_0123456789abcde",
            "msn_0123456789abcdef0",
            "msn_../../admin/xyz",
            "run_0123456789abcdef",
            "msn_0123456789abcdeg",
        ] {
            assert!(!mission_id_ok(bad), "{bad}");
        }
    }

    #[test]
    fn unknown_actions_are_refused_before_sending() {
        let id = "msn_0123456789abcdef";
        assert_eq!(
            action_route(id, "pause").unwrap().0,
            "/v1/missions/msn_0123456789abcdef/pause"
        );
        assert!(action_route(id, "resume").is_ok() && action_route(id, "stop").is_ok());
        // SECURITY: only the three actions and a real mission id make a route (CWE-20, CWE-22).
        for bad in ["", "delete", "pause/../stop", "PAUSE", "dossier", "events"] {
            assert!(
                matches!(action_route(id, bad), Err(AdminError::Invalid(_))),
                "{bad}"
            );
        }
        assert!(matches!(
            action_route("msn_bad", "pause"),
            Err(AdminError::Invalid(_))
        ));
    }

    #[test]
    fn switch_answers_parse_and_fail_closed() {
        let s = parse_switched(r#"{"object":"experimental","disabled":true,"stopped":3}"#).unwrap();
        assert_eq!(
            s,
            Switched {
                disabled: true,
                stopped: 3.0
            }
        );
        assert!(parse_switched(r#"{"object":"other","disabled":true}"#).is_err());
        assert!(parse_switched("not json").is_err());
    }

    #[test]
    fn dossiers_are_cleaned_and_bounded() {
        let long = "x".repeat(10_000) + "\nRESULT: 5 passed";
        let checks: Vec<Value> = (0..40)
            .map(|i| {
                serde_json::json!({"id": format!("c{i}"), "passed": true, "exit_code": 0,
                    "stdout": long, "stderr": "bad\u{1b}[31mred\u{202e}"})
            })
            .collect();
        let tasks: Vec<Value> = (0..500)
            .map(|i| serde_json::json!({"title": format!("t{i}"), "state": "done"}))
            .collect();
        let body = serde_json::json!({"object": "mission.dossier", "mission_id": "msn_0123456789abcdef",
            "goal": "make <b>it</b>\u{7}", "dossier": {"completed_at": 1, "cycles": 2, "tokens": 3,
            "verified_on": "debian12", "not_verified_on": ["win11"], "checks": checks, "tasks": tasks,
            "note": "ok"}})
        .to_string();
        let d = parse_dossier(&body).unwrap();
        assert_eq!(d.checks.len(), MAX_CHECKS);
        assert_eq!(d.tasks.len(), MAX_TASKS);
        // The end of the output is kept, where the test summary is, and nothing past the cap.
        assert!(d.checks[0].stdout.ends_with("RESULT: 5 passed"));
        assert!(d.checks[0].stdout.chars().count() <= OUTPUT_CHARS);
        // SECURITY: control and direction characters are stripped (CWE-117); markup stays text for the view.
        assert!(!d.checks[0].stderr.contains('\u{1b}') && !d.checks[0].stderr.contains('\u{202e}'));
        assert!(!d.goal.contains('\u{7}') && d.goal.contains("<b>"));
        assert_eq!(d.not_verified_on, vec!["win11".to_string()]);
        // Wrong object or no dossier fails closed.
        assert!(parse_dossier(r#"{"object":"mission","dossier":{}}"#).is_err());
        assert!(parse_dossier(r#"{"object":"mission.dossier"}"#).is_err());
    }
}
