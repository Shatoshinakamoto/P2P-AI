//! insight -- more read-only gateway views for the desktop app (redesign R2, slice 3;
//! docs/restructure/desktop-visibility-and-redesign.md, G-4, G-8, G-13, G-14 and G-16).
//!
//! Purpose: the operator sees why the scheduler would pick a node, what Autopilot missions do, how this gateway is
//! linked to others, what every gateway setting means, and which experimental features run. Nothing here starts,
//! stops or changes anything: the two POST calls are dry runs that the gateway answers without saving anything.
//!
//! | Call | Source |
//! |---|---|
//! | [`explain`] | `POST /v1/admin/scheduler/explain` (dry run of one placement; reserves nothing) |
//! | [`missions`] | `GET /v1/missions` and `GET /v1/missions/stats` (an admin key sees every mission) |
//! | [`experimental`] | `GET /v1/experimental` and `GET /v1/experimental/self-training` |
//! | [`federation`] | `GET /v1/admin/federation`, `/v1/admin/federation/hub`, `/v1/admin/federation/members`, `/v1/admin/discovery` |
//! | [`settings`] | `GET /v1/admin/config/schema` (every setting with its type, range and help; never current values) |
//! | [`check_settings`] | `POST /v1/admin/config/validate` (runs the gateway's own config rules on proposed values; saves nothing) |
//! | [`agent_runs`] | `GET /v1/admin/agents/runs` (every key's agent runs, summaries only; Go gateway from 2026-11-17) |
//!
//! Inputs and trust boundaries: the gateway's answers, which hold other people's claims (node names, member labels,
//! mission goals). Every string is cut to a bounded length without control characters and every list is capped
//! before it reaches the webview, which shows them as React text only (CWE-79, CWE-117, CWE-400). Values typed in the
//! webview (a model name, a trust level, proposed settings) are checked here with allow-lists before they are sent,
//! with the same rules the gateway applies (CWE-20).
//! Security: every call goes through [`Admin`], so the admin key stays in Rust and the TLS rules of `admin.rs` apply
//! (CWE-522, NIST SC-8). A feature that is off on the gateway (404 or 503) is reported as off, not as an error; other
//! failures fail closed with one plain message (CWE-209). Secret settings are never sent by [`check_settings`]: they
//! are set in Setup, which writes them to owner-only files (CWE-522).
//! Dependencies: serde and serde_json only (already in the crate); helpers from [`crate::observe`].

use crate::admin::{Admin, AdminError};
use crate::observe::{b, clean, f, list, older, s};
use serde::Serialize;
use serde_json::{json, Map, Value};

/// Most proposed settings in one check; the gateway's own limit is 128 (admin_ui.go `maxProposedSettings`).
const MAX_PROPOSED: usize = 128;
/// Longest proposed value; the gateway's own limit (admin_ui.go `maxProposedValue`).
const MAX_VALUE: usize = 4096;

/// True for a model name the explain route accepts: the gateway's `explainModelRe`,
/// `^[A-Za-z0-9][A-Za-z0-9._:/@+-]{0,199}$`. SECURITY: checked before sending (CWE-20).
pub fn model_ok(m: &str) -> bool {
    let b = m.as_bytes();
    !b.is_empty()
        && b.len() <= 200
        && b[0].is_ascii_alphanumeric()
        && b.iter()
            .all(|c| c.is_ascii_alphanumeric() || b"._:/@+-".contains(c))
}

/// True for a proposed setting name: the gateway's `envKeyRe`, `^GATEWAY_[A-Z0-9_]{1,64}$` (CWE-20).
pub fn setting_key_ok(k: &str) -> bool {
    let rest = match k.strip_prefix("GATEWAY_") {
        Some(r) => r.as_bytes(),
        None => return false,
    };
    !rest.is_empty()
        && rest.len() <= 64
        && rest
            .iter()
            .all(|c| c.is_ascii_uppercase() || c.is_ascii_digit() || *c == b'_')
}

/// Maps "this feature is off here" answers (404 from an admin route, 503 from an experimental one) to `None`.
fn off<T>(r: Result<T, AdminError>) -> Result<Option<T>, AdminError> {
    match r {
        Ok(v) => Ok(Some(v)),
        Err(AdminError::Status(404)) | Err(AdminError::Status(503)) => Ok(None),
        Err(e) => Err(e),
    }
}

fn parse(body: &str) -> Result<Value, AdminError> {
    serde_json::from_str(body).map_err(|_| AdminError::Answer)
}

fn strings(v: &Value, k: &str, max: usize, n: usize) -> Vec<String> {
    list(v, k)
        .take(max)
        .filter_map(Value::as_str)
        .map(|x| clean(x, n))
        .collect()
}

// ---------------------------------------------------------------- G-4 Why this node?

/// One node the scheduler could use, with its score broken down.
#[derive(Debug, Clone, Serialize, PartialEq)]
pub struct Candidate {
    pub node: String,
    pub cluster: String,
    pub state: String,
    pub score: f64,
    pub affinity: f64,
    pub headroom: f64,
    pub queue: f64,
    pub speed: f64,
    pub health: f64,
    pub latency: f64,
    /// True when the model is already loaded there.
    pub resident: bool,
    pub free_after_gb: f64,
    pub inflight: f64,
    pub tokens_per_s: f64,
    /// Idle models the node would unload to fit this one.
    pub evicts: Vec<String>,
}

/// One node the scheduler left out, with the reason.
#[derive(Debug, Clone, Serialize, PartialEq)]
pub struct Excluded {
    pub node: String,
    pub cluster: String,
    pub trust: String,
    pub reason: String,
}

/// The scheduler's explanation for one model.
#[derive(Debug, Clone, Serialize, PartialEq)]
pub struct Explain {
    pub model: String,
    pub need_gb: f64,
    pub trust: String,
    /// In the order the scheduler would try them.
    pub candidates: Vec<Candidate>,
    pub excluded: Vec<Excluded>,
    pub order: String,
}

/// Parses `POST /v1/admin/scheduler/explain`.
pub fn parse_explain(body: &str) -> Result<Explain, AdminError> {
    let v = parse(body)?;
    if !v.get("candidates").is_some_and(Value::is_array) {
        return Err(AdminError::Answer);
    }
    Ok(Explain {
        model: s(&v, "model", 200),
        need_gb: f(&v, "need_gb"),
        trust: s(&v, "trust", 16),
        candidates: list(&v, "candidates")
            .map(|c| {
                let k = c.get("components").cloned().unwrap_or(Value::Null);
                Candidate {
                    node: s(c, "node", 80),
                    cluster: s(c, "cluster", 40),
                    state: s(c, "state", 24),
                    score: f(c, "score"),
                    affinity: f(&k, "affinity"),
                    headroom: f(&k, "headroom"),
                    queue: f(&k, "queue"),
                    speed: f(&k, "speed"),
                    health: f(&k, "health"),
                    latency: f(&k, "latency"),
                    resident: b(c, "resident"),
                    free_after_gb: f(c, "free_after_gb"),
                    inflight: f(c, "inflight"),
                    tokens_per_s: f(c, "tokens_per_s"),
                    evicts: strings(c, "evicts", 16, 120),
                }
            })
            .collect(),
        excluded: list(&v, "excluded")
            .map(|x| Excluded {
                node: s(x, "node", 80),
                cluster: s(x, "cluster", 40),
                trust: s(x, "trust", 16),
                reason: s(x, "reason", 200),
            })
            .collect(),
        order: s(&v, "order", 200),
    })
}

/// Builds the explain request. `trust` is "" (any node) or private, trusted or public.
/// SECURITY: both values are allow-listed first, so nothing else reaches the gateway (CWE-20).
pub fn explain_body(model: &str, trust: &str) -> Result<String, AdminError> {
    let model = model.trim();
    if !model_ok(model) {
        return Err(AdminError::Invalid(
            "a model name is letters, digits and . _ : / @ + - (for example qwen2.5:7b)",
        ));
    }
    let mut body = json!({ "model": model });
    match trust {
        "" => {}
        "private" | "trusted" | "public" => body["trust"] = json!(trust),
        _ => {
            return Err(AdminError::Invalid(
                "trust must be private, trusted or public",
            ))
        }
    }
    Ok(body.to_string())
}

/// Asks the scheduler which node it would use for `model` and why. Reserves nothing.
pub fn explain(a: &Admin, model: &str, trust: &str) -> Result<Explain, AdminError> {
    let body = explain_body(model, trust)?;
    parse_explain(
        &a.send("POST", "/v1/admin/scheduler/explain", Some(body))
            .map_err(older)?,
    )
}

// ---------------------------------------------------------------- G-8 Missions

/// One Autopilot or auto-improve mission.
#[derive(Debug, Clone, Serialize, PartialEq)]
pub struct MissionRow {
    pub id: String,
    pub kind: String,
    pub project_id: String,
    pub key_id: String,
    pub state: String,
    /// Why it stopped or paused, in the gateway's words.
    pub reason: String,
    /// The goal someone typed; shortened. Untrusted text.
    pub goal: String,
    pub model: String,
    pub cycle: f64,
    pub max_cycles: f64,
    pub tokens: f64,
    pub checks_passed: f64,
    pub checks_total: f64,
    pub tasks_done: f64,
    pub tasks_total: f64,
    pub waiting_approval: bool,
    /// True when an Autopilot mission's completion dossier can be read.
    pub has_dossier: bool,
    pub updated_at: f64,
}

/// A count per state.
#[derive(Debug, Clone, Serialize, PartialEq)]
pub struct Count {
    pub name: String,
    pub n: f64,
}

/// Every mission on the gateway and the totals.
#[derive(Debug, Clone, Serialize, PartialEq)]
pub struct Missions {
    /// False when missions are not enabled on this gateway.
    pub enabled: bool,
    /// True when the admin switched every mission off.
    pub disabled: bool,
    pub states: Vec<Count>,
    pub cycles: f64,
    pub tokens: f64,
    pub tokens_today: f64,
    pub tokens_per_day_cap: f64,
    pub missions: Vec<MissionRow>,
}

fn counts(v: &Value, k: &str) -> Vec<Count> {
    let mut out: Vec<Count> = v
        .get(k)
        .and_then(Value::as_object)
        .map(|m| {
            m.iter()
                .take(32)
                .map(|(name, n)| Count {
                    name: clean(name, 32),
                    n: n.as_f64().filter(|x| x.is_finite()).unwrap_or(0.0),
                })
                .collect()
        })
        .unwrap_or_default();
    out.sort_by(|a, b| a.name.cmp(&b.name));
    out
}

/// Parses `GET /v1/missions` and `GET /v1/missions/stats`.
pub fn parse_missions(list_body: &str, stats_body: &str) -> Result<Missions, AdminError> {
    let l = parse(list_body)?;
    let st = parse(stats_body)?;
    if !l.get("data").is_some_and(Value::is_array) || !st.is_object() {
        return Err(AdminError::Answer);
    }
    Ok(Missions {
        enabled: true,
        disabled: b(&st, "disabled"),
        states: counts(&st, "missions"),
        cycles: f(&st, "cycles"),
        tokens: f(&st, "tokens"),
        tokens_today: f(&st, "tokens_today"),
        tokens_per_day_cap: f(&st, "tokens_per_day_cap"),
        missions: list(&l, "data")
            .map(|m| MissionRow {
                id: s(m, "id", 40),
                kind: s(m, "kind", 24),
                project_id: s(m, "project_id", 40),
                key_id: s(m, "key_id", 40),
                state: s(m, "state", 24),
                reason: s(m, "reason", 120),
                goal: s(m, "goal", 300),
                model: s(m, "model", 120),
                cycle: f(m, "cycle"),
                max_cycles: f(m, "max_cycles"),
                tokens: f(m, "tokens"),
                checks_passed: f(m, "checks_passed"),
                checks_total: f(m, "checks_total"),
                tasks_done: f(m, "tasks_done"),
                tasks_total: f(m, "tasks_total"),
                waiting_approval: b(m, "waiting_approval"),
                has_dossier: b(m, "has_dossier"),
                updated_at: f(m, "updated_at"),
            })
            .collect(),
    })
}

/// Reads every mission. A gateway without missions gives `enabled: false`.
pub fn missions(a: &Admin) -> Result<Missions, AdminError> {
    let l = match off(a.send("GET", "/v1/missions", None))? {
        Some(body) => body,
        None => {
            return Ok(Missions {
                enabled: false,
                disabled: false,
                states: vec![],
                cycles: 0.0,
                tokens: 0.0,
                tokens_today: 0.0,
                tokens_per_day_cap: 0.0,
                missions: vec![],
            })
        }
    };
    let st = a.send("GET", "/v1/missions/stats", None).map_err(older)?;
    parse_missions(&l, &st)
}

// ---------------------------------------------------------------- G-16 Experimental

/// Pass counts of one model in one environment from idle evaluations.
#[derive(Debug, Clone, Serialize, PartialEq)]
pub struct Score {
    pub model: String,
    pub environment: String,
    pub trust: String,
    pub tasks: f64,
    pub passed: f64,
    pub pass_rate: f64,
    pub last_at: f64,
}

/// Idle-time evaluations ("self-training"; no model is trained).
#[derive(Debug, Clone, Serialize, PartialEq)]
pub struct SelfTraining {
    pub paused: bool,
    pub eval_hours: f64,
    pub in_flight: f64,
    pub sent: f64,
    pub completed: f64,
    pub refused: f64,
    pub timeouts: f64,
    pub scores: Vec<Score>,
}

/// The experimental features and their switches, as the gateway reports them.
#[derive(Debug, Clone, Serialize, PartialEq)]
pub struct Experimental {
    pub missions_available: bool,
    pub autopilot_available: bool,
    /// True when the admin switched missions off.
    pub disabled: bool,
    pub max_active: f64,
    pub max_cycles: f64,
    pub max_hours: f64,
    pub tokens_per_day: f64,
    /// None when idle evaluations are not enabled on this gateway.
    pub self_training: Option<SelfTraining>,
}

/// Parses `GET /v1/experimental` and, when present, `GET /v1/experimental/self-training`.
pub fn parse_experimental(body: &str, st: Option<&str>) -> Result<Experimental, AdminError> {
    let v = parse(body)?;
    if v.get("object").and_then(Value::as_str) != Some("experimental") {
        return Err(AdminError::Answer);
    }
    let caps = v.get("caps").cloned().unwrap_or(Value::Null);
    let self_training = match st {
        None => None,
        Some(t) => {
            let t = parse(t)?;
            let n = t.get("counters").cloned().unwrap_or(Value::Null);
            Some(SelfTraining {
                paused: b(&t, "paused"),
                eval_hours: f(&t, "eval_hours"),
                in_flight: f(&t, "in_flight"),
                sent: f(&n, "sent"),
                completed: f(&n, "completed"),
                refused: f(&n, "refused"),
                timeouts: f(&n, "timeouts"),
                scores: list(&t, "scores")
                    .map(|r| Score {
                        model: s(r, "model", 120),
                        environment: s(r, "environment", 80),
                        trust: s(r, "trust", 16),
                        tasks: f(r, "tasks"),
                        passed: f(r, "passed"),
                        pass_rate: f(r, "pass_rate").clamp(0.0, 1.0),
                        last_at: f(r, "last_at"),
                    })
                    .collect(),
            })
        }
    };
    Ok(Experimental {
        missions_available: v.get("auto_improve").is_some_and(|x| b(x, "available")),
        autopilot_available: v.get("autopilot").is_some_and(|x| b(x, "available")),
        disabled: b(&v, "disabled"),
        max_active: f(&caps, "max_active"),
        max_cycles: f(&caps, "max_cycles"),
        max_hours: f(&caps, "max_hours"),
        tokens_per_day: f(&caps, "tokens_per_day"),
        self_training,
    })
}

/// Reads the experimental features' state.
pub fn experimental(a: &Admin) -> Result<Experimental, AdminError> {
    let body = a.send("GET", "/v1/experimental", None).map_err(older)?;
    let st = off(a.send("GET", "/v1/experimental/self-training?limit=100", None))?;
    parse_experimental(&body, st.as_deref())
}

// ---------------------------------------------------------------- G-13 Network and federation

/// This gateway as a member of a hub.
#[derive(Debug, Clone, Serialize, PartialEq)]
pub struct MemberLink {
    pub state: String,
    pub hub_url: String,
    pub hub_id: String,
    pub member_id: String,
    pub in_flight: f64,
    pub last_error: String,
    pub last_heartbeat_at: String,
    pub monthly_tokens: f64,
    pub max_concurrent: f64,
    pub prompt_tokens: f64,
    pub completion_tokens: f64,
    pub requests: f64,
}

/// One member gateway of this hub.
#[derive(Debug, Clone, Serialize, PartialEq)]
pub struct HubMember {
    pub member_id: String,
    /// The member's own label: its claim, untrusted text.
    pub label: String,
    pub status: String,
    pub trust: String,
    pub connected: bool,
    pub last_seen: String,
    pub cluster: String,
    pub entries: f64,
    pub in_flight: f64,
}

/// This gateway as a hub for other gateways.
#[derive(Debug, Clone, Serialize, PartialEq)]
pub struct Hub {
    pub hub_id: String,
    pub listen: String,
    pub pending: f64,
    pub approved: f64,
    pub revoked: f64,
    pub connected: f64,
    pub tokens: f64,
    pub members: Vec<HubMember>,
}

/// Signed adverts in discovery directories.
#[derive(Debug, Clone, Serialize, PartialEq)]
pub struct Discovery {
    pub gateway_id: String,
    pub enrollment: String,
    pub directories: f64,
}

/// How this gateway is linked to others. Each part is None when it is off.
#[derive(Debug, Clone, Serialize, PartialEq)]
pub struct Federation {
    pub member: Option<MemberLink>,
    pub hub: Option<Hub>,
    pub discovery: Option<Discovery>,
}

/// Parses the four federation answers; `None` for a part that is off.
pub fn parse_federation(
    member: Option<&str>,
    hub: Option<&str>,
    members: Option<&str>,
    disc: Option<&str>,
) -> Result<Federation, AdminError> {
    let member = match member {
        None => None,
        Some(m) => {
            let v = parse(m)?;
            let lim = v.get("limits").cloned().unwrap_or(Value::Null);
            let u = v.get("usage").cloned().unwrap_or(Value::Null);
            Some(MemberLink {
                state: s(&v, "state", 24),
                hub_url: s(&v, "hub_url", 200),
                hub_id: s(&v, "hub_id", 80),
                member_id: s(&v, "member_id", 80),
                in_flight: f(&v, "in_flight"),
                last_error: s(&v, "last_error", 200),
                last_heartbeat_at: s(&v, "last_heartbeat_at", 40),
                monthly_tokens: f(&lim, "monthly_tokens"),
                max_concurrent: f(&lim, "max_concurrent"),
                prompt_tokens: f(&u, "prompt_tokens"),
                completion_tokens: f(&u, "completion_tokens"),
                requests: f(&u, "requests"),
            })
        }
    };
    let hub = match hub {
        None => None,
        Some(h) => {
            let v = parse(h)?;
            let c = v.get("members").cloned().unwrap_or(Value::Null);
            let rows = match members {
                Some(m) => {
                    let mv = parse(m)?;
                    list(&mv, "members")
                        .map(|m| HubMember {
                            member_id: s(m, "member_id", 64),
                            label: s(m, "label", 80),
                            status: s(m, "status", 16),
                            trust: s(m, "trust", 16),
                            connected: b(m, "connected"),
                            last_seen: s(m, "last_seen", 40),
                            cluster: s(m, "cluster", 40),
                            entries: m
                                .get("entries")
                                .and_then(Value::as_array)
                                .map_or(0.0, |a| a.len() as f64),
                            in_flight: f(m, "in_flight"),
                        })
                        .collect()
                }
                None => vec![],
            };
            Some(Hub {
                hub_id: s(&v, "hub_id", 80),
                listen: s(&v, "listen", 80),
                pending: f(&c, "pending"),
                approved: f(&c, "approved"),
                revoked: f(&c, "revoked"),
                connected: f(&v, "connected"),
                tokens: f(&v, "tokens"),
                members: rows,
            })
        }
    };
    let discovery = match disc {
        None => None,
        Some(d) => {
            let v = parse(d)?;
            Some(Discovery {
                gateway_id: s(&v, "gateway_id", 80),
                enrollment: s(&v, "enrollment", 24),
                directories: v
                    .get("directories")
                    .and_then(Value::as_array)
                    .map_or(0.0, |a| a.len() as f64),
            })
        }
    };
    Ok(Federation {
        member,
        hub,
        discovery,
    })
}

/// Reads how this gateway is linked to others. Parts that are off are left out.
pub fn federation(a: &Admin) -> Result<Federation, AdminError> {
    let member = off(a.send("GET", "/v1/admin/federation", None))?;
    let hub = off(a.send("GET", "/v1/admin/federation/hub", None))?;
    let members = match hub {
        Some(_) => off(a.send("GET", "/v1/admin/federation/members", None))?,
        None => None,
    };
    let disc = off(a.send("GET", "/v1/admin/discovery", None))?;
    parse_federation(
        member.as_deref(),
        hub.as_deref(),
        members.as_deref(),
        disc.as_deref(),
    )
}

// ---------------------------------------------------------------- G-5 Agent runs

/// One agent run, as a summary: never its prompt, result or tool arguments.
#[derive(Debug, Clone, Serialize, PartialEq)]
pub struct AgentRunRow {
    pub id: String,
    pub key_id: String,
    pub project_id: String,
    pub model: String,
    /// queued, running, completed, failed or cancelled.
    pub state: String,
    /// The gateway's error code when the run failed.
    pub error: String,
    pub steps: f64,
    pub max_steps: f64,
    pub tool_calls: f64,
    pub tokens: f64,
    /// Tool names the run may call.
    pub tools: Vec<String>,
    /// The tool waiting for a person's approval, or empty.
    pub waiting_tool: String,
    pub created_at: f64,
    pub finished_at: f64,
}

/// Every key's agent runs on this gateway.
#[derive(Debug, Clone, Serialize, PartialEq)]
pub struct AgentRuns {
    /// False when agent runs are off on this gateway (or the gateway is older than the route).
    pub enabled: bool,
    pub states: Vec<Count>,
    pub waiting_approval: f64,
    pub runs: Vec<AgentRunRow>,
}

/// Parses `GET /v1/admin/agents/runs`.
pub fn parse_agent_runs(body: &str) -> Result<AgentRuns, AdminError> {
    let v = parse(body)?;
    if !v.get("data").is_some_and(Value::is_array) {
        return Err(AdminError::Answer);
    }
    Ok(AgentRuns {
        enabled: true,
        states: counts(&v, "states"),
        waiting_approval: f(&v, "waiting_approval"),
        runs: list(&v, "data")
            .map(|r| {
                let u = r.get("usage").cloned().unwrap_or(Value::Null);
                let e = r.get("error").cloned().unwrap_or(Value::Null);
                let p = r.get("pending_approval").cloned().unwrap_or(Value::Null);
                AgentRunRow {
                    id: s(r, "id", 64),
                    key_id: s(r, "key_id", 40),
                    project_id: s(r, "project_id", 40),
                    model: s(r, "model", 120),
                    state: s(r, "state", 16),
                    error: s(&e, "code", 64),
                    steps: f(r, "steps"),
                    max_steps: f(r, "max_steps"),
                    tool_calls: f(r, "tool_calls"),
                    tokens: f(&u, "total_tokens"),
                    tools: strings(r, "tools", 32, 64),
                    waiting_tool: s(&p, "tool", 64),
                    created_at: f(r, "created_at"),
                    finished_at: f(r, "finished_at"),
                }
            })
            .collect(),
    })
}

/// Reads every key's agent runs. A gateway without agent runs, or older than the route, gives `enabled: false`.
pub fn agent_runs(a: &Admin) -> Result<AgentRuns, AdminError> {
    match off(a.send("GET", "/v1/admin/agents/runs?limit=200", None))? {
        Some(body) => parse_agent_runs(&body),
        None => Ok(AgentRuns {
            enabled: false,
            states: vec![],
            waiting_approval: 0.0,
            runs: vec![],
        }),
    }
}

// ---------------------------------------------------------------- G-14 Settings

/// One gateway setting as the schema describes it (never its current value).
#[derive(Debug, Clone, Serialize, PartialEq)]
pub struct Setting {
    /// Without the `GATEWAY_` prefix.
    pub key: String,
    pub group: String,
    /// string, bool, integer, number, list, choice or secret.
    pub kind: String,
    pub default: String,
    pub min: Option<f64>,
    pub max: Option<f64>,
    pub options: Vec<String>,
    pub help: String,
}

/// One preset: a named set of values.
#[derive(Debug, Clone, Serialize, PartialEq)]
pub struct Preset {
    pub id: String,
    pub name: String,
    pub help: String,
    /// (key without prefix, value), sorted by key.
    pub values: Vec<(String, String)>,
}

/// Every setting and preset.
#[derive(Debug, Clone, Serialize, PartialEq)]
pub struct Settings {
    pub settings: Vec<Setting>,
    pub presets: Vec<Preset>,
}

fn opt_num(v: &Value, k: &str) -> Option<f64> {
    v.get(k).and_then(Value::as_f64).filter(|x| x.is_finite())
}

/// Parses `GET /v1/admin/config/schema`.
pub fn parse_settings(body: &str) -> Result<Settings, AdminError> {
    let v = parse(body)?;
    if !v.get("settings").is_some_and(Value::is_array) {
        return Err(AdminError::Answer);
    }
    Ok(Settings {
        settings: list(&v, "settings")
            .map(|x| Setting {
                key: s(x, "key", 64),
                group: s(x, "group", 32),
                kind: s(x, "type", 16),
                default: s(x, "default", 200),
                min: opt_num(x, "min"),
                max: opt_num(x, "max"),
                options: strings(x, "options", 32, 64),
                help: s(x, "help", 1000),
            })
            .filter(|x| !x.key.is_empty())
            .collect(),
        presets: list(&v, "presets")
            .take(16)
            .map(|p| {
                let mut values: Vec<(String, String)> = p
                    .get("values")
                    .and_then(Value::as_object)
                    .map(|m| {
                        m.iter()
                            .take(MAX_PROPOSED)
                            .map(|(k, val)| (clean(k, 64), clean(val.as_str().unwrap_or(""), 200)))
                            .collect()
                    })
                    .unwrap_or_default();
                values.sort();
                Preset {
                    id: s(p, "id", 32),
                    name: s(p, "name", 64),
                    help: s(p, "help", 400),
                    values,
                }
            })
            .collect(),
    })
}

/// Reads the gateway's settings reference.
pub fn settings(a: &Admin) -> Result<Settings, AdminError> {
    parse_settings(
        &a.send("GET", "/v1/admin/config/schema", None)
            .map_err(older)?,
    )
}

/// The gateway's verdict on proposed settings.
#[derive(Debug, Clone, Serialize, PartialEq)]
pub struct Check {
    pub valid: bool,
    /// The first setting that failed, when the gateway names one.
    pub key: String,
    pub error: String,
    pub note: String,
}

/// Builds the validate request from (name, value) pairs. Names may be given with or without `GATEWAY_`.
/// SECURITY: names are allow-listed, values bounded, at most [`MAX_PROPOSED`] pairs, and the secret names in
/// `secret_keys` are refused, so a secret is never typed into this page or sent from it (CWE-20, CWE-522).
pub fn check_body(
    pairs: &[(String, String)],
    secret_keys: &[String],
) -> Result<String, AdminError> {
    if pairs.is_empty() || pairs.len() > MAX_PROPOSED {
        return Err(AdminError::Invalid("give from 1 to 128 settings to check"));
    }
    let mut env = Map::new();
    for (k, val) in pairs {
        let k = k.trim().to_ascii_uppercase();
        let k = if k.starts_with("GATEWAY_") {
            k
        } else {
            format!("GATEWAY_{k}")
        };
        if !setting_key_ok(&k) {
            return Err(AdminError::Invalid(
                "a setting name is capital letters, digits and _ (for example IP_RATE_RPS)",
            ));
        }
        if secret_keys.iter().any(|s| format!("GATEWAY_{s}") == k) {
            return Err(AdminError::Invalid(
                "secrets are set in Setup, not checked here",
            ));
        }
        if val.len() > MAX_VALUE || val.chars().any(char::is_control) {
            return Err(AdminError::Invalid(
                "a value is one line of at most 4096 characters",
            ));
        }
        env.insert(k, Value::String(val.trim().to_string()));
    }
    // "overlay": the Go gateway (2026-11-17 and later) lays these values over its own running settings, so one
    // change is judged against the real configuration instead of alone. Older gateways ignore the field.
    Ok(json!({ "env": env, "overlay": true }).to_string())
}

/// Parses `POST /v1/admin/config/validate`.
pub fn parse_check(body: &str) -> Result<Check, AdminError> {
    let v = parse(body)?;
    if !v.get("valid").is_some_and(Value::is_boolean) {
        return Err(AdminError::Answer);
    }
    Ok(Check {
        valid: b(&v, "valid"),
        key: s(&v, "key", 80),
        error: s(&v, "error", 400),
        note: s(&v, "note", 400),
    })
}

/// Asks the gateway whether proposed settings pass its own rules. Saves nothing. A 400 names an unknown setting.
/// SECURITY: the secret names come from the gateway's own schema, read here, not from the webview (CWE-602).
pub fn check_settings(a: &Admin, pairs: &[(String, String)]) -> Result<Check, AdminError> {
    let secret_keys: Vec<String> = settings(a)?
        .settings
        .into_iter()
        .filter(|x| x.kind == "secret")
        .map(|x| x.key)
        .collect();
    let body = check_body(pairs, &secret_keys)?;
    match a.send("POST", "/v1/admin/config/validate", Some(body)) {
        Err(AdminError::Status(400)) => Ok(Check {
            valid: false,
            key: String::new(),
            error: "the gateway does not know one of these settings".into(),
            note: String::new(),
        }),
        r => parse_check(&r.map_err(older)?),
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn model_and_setting_names_are_allow_listed() {
        for ok in ["qwen2.5:7b", "library/llama3@sha256", "a", "m+x/y-z_1"] {
            assert!(model_ok(ok), "{ok}");
        }
        for bad in ["", "-x", ".x", "a b", "a;b", "a\nb", &"a".repeat(201)] {
            assert!(!model_ok(bad), "{bad}");
        }
        assert!(setting_key_ok("GATEWAY_IP_RATE_RPS"));
        for bad in [
            "IP_RATE_RPS",
            "GATEWAY_",
            "GATEWAY_ip",
            "GATEWAY_A-B",
            "GATEWAY_A B",
        ] {
            assert!(!setting_key_ok(bad), "{bad}");
        }
    }

    #[test]
    fn explain_body_checks_values() {
        assert_eq!(
            explain_body(" qwen2.5:7b ", "").unwrap(),
            "{\"model\":\"qwen2.5:7b\"}"
        );
        assert!(explain_body("m", "trusted")
            .unwrap()
            .contains("\"trust\":\"trusted\""));
        assert!(explain_body("m", "root").is_err());
        assert!(explain_body("--x", "").is_err());
    }

    #[test]
    fn explain_parses_scores_and_reasons() {
        let body = "{\"model\":\"m\",\"need_gb\":4.5,\"trust\":\"public\",\"candidates\":[{\"node\":\"n1\",\"cluster\":\"mid\",\"state\":\"ready\",\"score\":3.2,\"components\":{\"affinity\":1,\"headroom\":0.5,\"queue\":1,\"speed\":0.3,\"health\":0.2,\"latency\":0.2},\"resident\":true,\"free_after_gb\":2,\"inflight\":0,\"tokens_per_s\":40,\"evicts\":[\"old:1b\"]}],\"excluded\":[{\"node\":\"n2\\u001b[31m\",\"cluster\":\"edge\",\"trust\":\"public\",\"reason\":\"not enough memory\"}],\"order\":\"tier then score\"}";
        let e = parse_explain(body).unwrap();
        assert_eq!(e.candidates[0].affinity, 1.0);
        assert_eq!(e.candidates[0].evicts, vec!["old:1b"]);
        assert_eq!(e.excluded[0].node, "n2[31m", "control characters removed");
        assert_eq!(parse_explain("{}"), Err(AdminError::Answer));
    }

    #[test]
    fn missions_parse_and_sort_states() {
        let l = "{\"object\":\"list\",\"data\":[{\"id\":\"msn_0123456789abcdef\",\"kind\":\"autopilot\",\"state\":\"running\",\"goal\":\"fix\\ttests\",\"cycle\":2,\"max_cycles\":10,\"checks_passed\":1,\"checks_total\":3,\"waiting_approval\":true}]}";
        let st = "{\"missions\":{\"running\":1,\"done\":4},\"cycles\":9,\"tokens\":1200,\"tokens_today\":300,\"tokens_per_day_cap\":100000,\"disabled\":false}";
        let m = parse_missions(l, st).unwrap();
        assert!(m.enabled);
        assert_eq!(m.states[0].name, "done");
        assert_eq!(m.missions[0].goal, "fixtests");
        assert!(m.missions[0].waiting_approval);
        assert_eq!(parse_missions("{}", st), Err(AdminError::Answer));
    }

    #[test]
    fn experimental_with_and_without_self_training() {
        let body = "{\"object\":\"experimental\",\"auto_improve\":{\"available\":true},\"autopilot\":{\"available\":false},\"disabled\":true,\"caps\":{\"max_active\":4,\"tokens_per_day\":5000}}";
        let e = parse_experimental(body, None).unwrap();
        assert!(e.missions_available && !e.autopilot_available && e.disabled);
        assert_eq!(e.max_active, 4.0);
        assert!(e.self_training.is_none());
        let st = "{\"paused\":true,\"eval_hours\":6,\"counters\":{\"sent\":5,\"completed\":4},\"scores\":[{\"model\":\"m\",\"tasks\":4,\"passed\":3,\"pass_rate\":7}]}";
        let e = parse_experimental(body, Some(st)).unwrap();
        let t = e.self_training.unwrap();
        assert!(t.paused);
        assert_eq!(t.scores[0].pass_rate, 1.0, "rate clamped to 0..1");
        assert_eq!(parse_experimental("{}", None), Err(AdminError::Answer));
    }

    #[test]
    fn federation_parts_are_optional() {
        let f0 = parse_federation(None, None, None, None).unwrap();
        assert!(f0.member.is_none() && f0.hub.is_none() && f0.discovery.is_none());
        let hub = "{\"enabled\":true,\"hub_id\":\"h1\",\"listen\":\"0.0.0.0:8444\",\"members\":{\"pending\":1,\"approved\":2,\"revoked\":0},\"connected\":2,\"tokens\":1}";
        let members = "{\"members\":[{\"member_id\":\"m1\",\"label\":\"lab\",\"status\":\"approved\",\"trust\":\"trusted\",\"connected\":true,\"entries\":[\"a\",\"b\"]}]}";
        let disc = "{\"gateway_id\":\"g\",\"enrollment\":\"open\",\"directories\":[{},{}]}";
        let f1 = parse_federation(None, Some(hub), Some(members), Some(disc)).unwrap();
        let h = f1.hub.unwrap();
        assert_eq!(h.approved, 2.0);
        assert_eq!(h.members[0].entries, 2.0);
        assert_eq!(f1.discovery.unwrap().directories, 2.0);
        assert_eq!(
            parse_federation(Some("<html>"), None, None, None),
            Err(AdminError::Answer)
        );
    }

    #[test]
    fn settings_and_checks() {
        let body = "{\"settings\":[{\"key\":\"IP_RATE_RPS\",\"group\":\"limits\",\"type\":\"number\",\"default\":\"10\",\"min\":0,\"max\":1000,\"help\":\"Per IP\"},{\"key\":\"\"}],\"presets\":[{\"id\":\"home-lab\",\"name\":\"Home lab\",\"help\":\"h\",\"values\":{\"Z\":\"1\",\"A\":\"2\"}}]}";
        let st = parse_settings(body).unwrap();
        assert_eq!(st.settings.len(), 1, "a setting without a key is dropped");
        assert_eq!(st.settings[0].max, Some(1000.0));
        assert_eq!(st.presets[0].values[0].0, "A", "values sorted");
        let secrets = vec!["ADMIN_KEY".to_string()];
        let b = check_body(&[("ip_rate_rps".into(), " 30 ".into())], &secrets).unwrap();
        assert_eq!(
            b,
            "{\"env\":{\"GATEWAY_IP_RATE_RPS\":\"30\"},\"overlay\":true}"
        );
        assert!(check_body(&[("ADMIN_KEY".into(), "x".into())], &secrets).is_err());
        assert!(check_body(&[("A".into(), "x\ny".into())], &secrets).is_err());
        assert!(check_body(&[], &secrets).is_err());
        assert!(check_body(&[("A-B".into(), "1".into())], &secrets).is_err());
        let c =
            parse_check("{\"valid\":false,\"key\":\"GATEWAY_IP_RATE_RPS\",\"error\":\"too big\"}")
                .unwrap();
        assert!(!c.valid);
        assert_eq!(parse_check("{}"), Err(AdminError::Answer));
    }

    #[test]
    fn agent_runs_parse_summaries() {
        let body = "{\"object\":\"list\",\"data\":[{\"id\":\"run_1\",\"key_id\":\"k0123456789\",\"project_id\":\"p\",\"model\":\"m\",\"state\":\"failed\",\"error\":{\"code\":\"timeout\"},\"steps\":3,\"max_steps\":8,\"tool_calls\":2,\"usage\":{\"total_tokens\":99},\"tools\":[\"read_file\"],\"pending_approval\":{\"tool\":\"write_file\"},\"created_at\":5}],\"states\":{\"failed\":1},\"waiting_approval\":1}";
        let r = parse_agent_runs(body).unwrap();
        assert!(r.enabled);
        assert_eq!(r.runs[0].error, "timeout");
        assert_eq!(r.runs[0].tokens, 99.0);
        assert_eq!(r.runs[0].waiting_tool, "write_file");
        assert_eq!(r.states[0].name, "failed");
        assert_eq!(parse_agent_runs("{}"), Err(AdminError::Answer));
    }

    #[test]
    fn off_maps_missing_features() {
        assert_eq!(off::<u8>(Err(AdminError::Status(404))), Ok(None));
        assert_eq!(off::<u8>(Err(AdminError::Status(503))), Ok(None));
        assert_eq!(
            off::<u8>(Err(AdminError::Status(401))),
            Err(AdminError::Status(401))
        );
        assert_eq!(off(Ok(1u8)), Ok(Some(1)));
    }
}
