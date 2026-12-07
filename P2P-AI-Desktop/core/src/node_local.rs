//! node_local -- what this computer's own node and its Ollama report, for the Node pages (redesign R3, V8 Models and
//! V9 This computer; docs/restructure/desktop-visibility-and-redesign.md sections 2.1 and 5.4).
//!
//! Purpose: in Node mode the app has no gateway of its own to ask, so it asks the node container of this setup. The
//! node's status server listens on the container's own loopback (127.0.0.1:8081, `status_listen` must be loopback), and
//! the node reaches Ollama (bundled, or the host's through ollama-guard) on the internal `backend` network. The app runs
//! `docker compose -p p2p-volunteer exec -T p2p-node wget -q -T 5 -O - URL` with one of three fixed URLs:
//!
//! | Probe | URL | Gives |
//! |---|---|---|
//! | [`Probe::Status`] | `http://127.0.0.1:8081/status` | node id, mode, registered, version, hardware with current GPU readings, loaded models, job counters |
//! | [`Probe::Tags`] | `{ollama}/api/tags` | the models Ollama holds: size on disk, digest, family, quantization |
//! | [`Probe::Running`] | `{ollama}/api/ps` | the models in memory now, with VRAM use |
//! | [`Probe::Activity`] | `http://127.0.0.1:8081/activity?limit=200` | the last commands the gateway sent and how each ended (NODE-SPEC 9.1, metadata only) |
//!
//! `{ollama}` is the node's `P2P_NODE_OLLAMA_URL` from this setup's `.env`, allowed only as `http://ollama:11434` or
//! `http://ollama-guard:11434` (the two the setup writes). No port is published and nothing in the stack changes.
//!
//! Inputs and trust boundaries: `.env` is the operator's trusted configuration but is still checked against that fixed
//! list (CWE-20, CWE-918: no other address can be asked). The answers come from the node and from Ollama, whose model
//! names are chosen by whoever published the model: every string is cut and stripped of control characters and every
//! list capped before the webview sees it (CWE-117, CWE-400); the view renders them as text only (CWE-79).
//! Security: argument arrays only, never a shell string (CWE-78, CWE-88); only our Compose project and its node
//! service (NIST AC-6); read-only GETs; wget's own 5 s timeout bounds each probe (CWE-400). Nothing here sends a
//! prompt, a key or a file.
//! Dependencies: serde and serde_json only (already in the crate); helpers from [`crate::observe`].

use crate::observe::{b, clean, f, list, s};
use serde::Serialize;
use serde_json::Value;

/// The node service of deploy/volunteer/compose.yml.
pub const NODE_SERVICE: &str = "p2p-node";
/// The node's status server inside its container (the Go node's default `status_listen`).
const STATUS_URL: &str = "http://127.0.0.1:8081/status";
/// The node's activity list (Go node 2026-11-17 and later; older nodes answer 404).
const ACTIVITY_URL: &str = "http://127.0.0.1:8081/activity?limit=200";
/// The Ollama addresses setup writes for the node; the first is the default.
const OLLAMA_URLS: [&str; 2] = ["http://ollama:11434", "http://ollama-guard:11434"];
/// Most rows kept from one answer (CWE-400).
const MAX_ROWS: usize = 256;

/// One of the four fixed questions the app may ask through the node container.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum Probe {
    Status,
    Tags,
    Running,
    Activity,
}

/// The node's Ollama address from `.env` (`P2P_NODE_OLLAMA_URL`, last line wins), when it is one of the two setup
/// writes; the default when unset. `None` for anything else, so no other address can be asked (CWE-918).
pub fn ollama_url(env: &str) -> Option<&'static str> {
    let v = env
        .lines()
        .rev()
        .find_map(|l| l.trim().strip_prefix("P2P_NODE_OLLAMA_URL="))
        .map(|v| v.trim().trim_matches('"').trim_end_matches('/'));
    match v {
        None | Some("") => Some(OLLAMA_URLS[0]),
        Some(x) => OLLAMA_URLS.iter().copied().find(|u| *u == x),
    }
}

/// The models this node serves, from `.env` (`P2P_NODE_MODELS`, comma separated), cleaned and bounded.
pub fn served_models(env: &str) -> Vec<String> {
    env.lines()
        .rev()
        .find_map(|l| l.trim().strip_prefix("P2P_NODE_MODELS="))
        .map(|v| {
            v.trim()
                .trim_matches('"')
                .split(',')
                .map(|m| clean(m.trim(), 200))
                .filter(|m| !m.is_empty())
                .take(64)
                .collect()
        })
        .unwrap_or_default()
}

/// The arguments after `docker compose -p p2p-volunteer` for one probe.
/// SECURITY: a fixed service and a URL built only from fixed parts (CWE-78, CWE-88, CWE-918).
pub fn exec_args(p: Probe, ollama: &'static str) -> Vec<String> {
    let url = match p {
        Probe::Status => STATUS_URL.to_string(),
        Probe::Tags => format!("{ollama}/api/tags"),
        Probe::Running => format!("{ollama}/api/ps"),
        Probe::Activity => ACTIVITY_URL.to_string(),
    };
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
        url.as_str(),
    ]
    .iter()
    .map(|a| a.to_string())
    .collect()
}

/// One GPU as the node reports it, with its current readings.
#[derive(Debug, Clone, Serialize, PartialEq)]
pub struct GpuRow {
    pub vendor: String,
    pub model: String,
    pub vram_gb: f64,
    pub vram_free_gb: f64,
    pub util_pct: f64,
    pub temp_c: f64,
}

/// A count per name.
#[derive(Debug, Clone, Serialize, PartialEq)]
pub struct Count {
    pub name: String,
    pub n: f64,
}

/// One upstream the node serves (ADR-039): its main gateway first, then the extra gateways or Dev-Orchestrators it
/// joined. Names and ids are the node's own config, still cleaned and bounded like every other field (CWE-117).
#[derive(Debug, Clone, Serialize, PartialEq)]
pub struct UpstreamRow {
    pub name: String,
    /// `gateway` or `dev-orchestrator` (anything else is shown as `unknown`).
    pub kind: String,
    pub gateway_id: String,
    pub online: bool,
    pub running: f64,
    pub queued: f64,
    pub available: f64,
    /// True while this upstream may only use idle capacity (main-first mode).
    pub standby: bool,
}

/// The node's own status (loopback `/status`).
#[derive(Debug, Clone, Serialize, PartialEq)]
pub struct NodeStatus {
    pub peer_id: String,
    pub mode: String,
    pub registered: bool,
    pub version: String,
    pub cpu_cores: f64,
    pub ram_gb: f64,
    pub gpus: Vec<GpuRow>,
    /// Models the node has loaded and advertises.
    pub loaded: Vec<String>,
    pub counters: Vec<Count>,
    pub active_jobs: f64,
    /// `main-first` or `parallel` (empty on a node from before ADR-039).
    pub upstream_mode: String,
    /// At most 8 upstreams: main plus the 7 extras a node may join.
    pub upstreams: Vec<UpstreamRow>,
}

/// Parses the node's `/status`. `None` when the answer is not a node status.
pub fn parse_status(body: &str) -> Option<NodeStatus> {
    let v: Value = serde_json::from_str(body).ok()?;
    if !v.get("peer_id").is_some_and(Value::is_string) {
        return None;
    }
    let hw = v.get("hardware").cloned().unwrap_or(Value::Null);
    let mut counters: Vec<Count> = v
        .get("counters")
        .and_then(Value::as_object)
        .map(|m| {
            m.iter()
                .take(64)
                .map(|(k, n)| Count {
                    name: clean(k, 48),
                    n: n.as_f64().filter(|x| x.is_finite()).unwrap_or(0.0),
                })
                .collect()
        })
        .unwrap_or_default();
    counters.sort_by(|a, b| a.name.cmp(&b.name));
    Some(NodeStatus {
        peer_id: s(&v, "peer_id", 80),
        mode: s(&v, "mode", 24),
        registered: b(&v, "registered"),
        version: s(&v, "version", 40),
        cpu_cores: f(&hw, "cpu_cores"),
        ram_gb: f(&hw, "ram_gb"),
        gpus: list(&hw, "gpus")
            .take(16)
            .map(|g| GpuRow {
                vendor: s(g, "vendor", 40),
                model: s(g, "model", 120),
                vram_gb: f(g, "vram_gb"),
                vram_free_gb: f(g, "vram_free_gb"),
                util_pct: f(g, "util_pct").clamp(0.0, 100.0),
                temp_c: f(g, "temp_c"),
            })
            .collect(),
        loaded: list(&v, "loaded")
            .take(MAX_ROWS)
            .filter_map(Value::as_str)
            .map(|m| clean(m, 200))
            .collect(),
        counters,
        active_jobs: f(&v, "active_jobs"),
        upstream_mode: match v.get("upstream_mode").and_then(Value::as_str) {
            // SECURITY: allow-list; the view never shows a free-form mode string (CWE-20).
            Some(m @ ("main-first" | "parallel")) => m.to_string(),
            _ => String::new(),
        },
        // SECURITY: bounded list; counts kept finite and non-negative (CWE-400, CWE-20).
        upstreams: list(&v, "upstreams")
            .take(8)
            .map(|u| UpstreamRow {
                name: s(u, "name", 64),
                kind: match u.get("kind").and_then(Value::as_str) {
                    Some(k @ ("gateway" | "dev-orchestrator")) => k.to_string(),
                    _ => "unknown".into(),
                },
                gateway_id: s(u, "gateway_id", 64),
                online: b(u, "online"),
                running: f(u, "running").max(0.0),
                queued: f(u, "queued").max(0.0),
                available: f(u, "available").max(0.0),
                standby: b(u, "standby"),
            })
            .collect(),
    })
}

/// One model Ollama holds on disk.
#[derive(Debug, Clone, Serialize, PartialEq)]
pub struct LocalModel {
    pub name: String,
    pub size_bytes: f64,
    /// Ollama's sha256 digest of the model (64 hex), or empty when it reports none.
    pub digest: String,
    pub modified_at: String,
    pub family: String,
    pub parameter_size: String,
    pub quantization: String,
}

/// Parses Ollama's `/api/tags`. `None` when the answer has no model list.
pub fn parse_tags(body: &str) -> Option<Vec<LocalModel>> {
    let v: Value = serde_json::from_str(body).ok()?;
    if !v.get("models").is_some_and(Value::is_array) {
        return None;
    }
    Some(
        list(&v, "models")
            .take(MAX_ROWS)
            .map(|m| {
                let d = m.get("details").cloned().unwrap_or(Value::Null);
                let digest = s(m, "digest", 80);
                LocalModel {
                    name: s(m, "name", 200),
                    size_bytes: f(m, "size"),
                    // SECURITY: only a well-formed digest is shown as one; anything else is dropped (CWE-20).
                    digest: if digest.len() == 64 && digest.bytes().all(|c| c.is_ascii_hexdigit()) {
                        digest.to_ascii_lowercase()
                    } else {
                        String::new()
                    },
                    modified_at: s(m, "modified_at", 40),
                    family: s(&d, "family", 40),
                    parameter_size: s(&d, "parameter_size", 16),
                    quantization: s(&d, "quantization_level", 24),
                }
            })
            .collect(),
    )
}

/// One model in memory now.
#[derive(Debug, Clone, Serialize, PartialEq)]
pub struct RunningModel {
    pub name: String,
    pub size_bytes: f64,
    pub vram_bytes: f64,
    pub expires_at: String,
}

/// Parses Ollama's `/api/ps`. `None` when the answer has no model list.
pub fn parse_running(body: &str) -> Option<Vec<RunningModel>> {
    let v: Value = serde_json::from_str(body).ok()?;
    if !v.get("models").is_some_and(Value::is_array) {
        return None;
    }
    Some(
        list(&v, "models")
            .take(MAX_ROWS)
            .map(|m| RunningModel {
                name: s(m, "name", 200),
                size_bytes: f(m, "size"),
                vram_bytes: f(m, "size_vram"),
                expires_at: s(m, "expires_at", 40),
            })
            .collect(),
    )
}

/// Everything the Node pages show about this computer. Each part fails on its own: a stopped node still lets the
/// models show, and the reason for a missing part is in its `_error` (a plain sentence, CWE-209).
#[derive(Debug, Clone, Serialize, PartialEq, Default)]
pub struct NodeLocal {
    pub node: Option<NodeStatus>,
    pub node_error: String,
    /// The models this node is set to serve (`P2P_NODE_MODELS`).
    pub served: Vec<String>,
    pub models: Vec<LocalModel>,
    pub running: Vec<RunningModel>,
    pub models_error: String,
}

/// One command the gateway sent this node and how it ended (NODE-SPEC 9.1). Metadata only: the node never keeps a
/// prompt, an answer, file contents or a key, and every string is cleaned again here (CWE-117).
#[derive(Debug, Clone, Serialize, PartialEq)]
pub struct ActivityRow {
    /// Unix seconds when the command arrived.
    pub time: i64,
    pub command: String,
    pub tool: String,
    pub path: String,
    pub workspace: String,
    pub model: String,
    /// ok | refused | failed | forwarded; anything else becomes "unknown".
    pub outcome: String,
    pub code: String,
    pub ms: f64,
}

/// The node's activity list, or why it could not be read (a plain sentence, CWE-209).
#[derive(Debug, Clone, Serialize, PartialEq, Default)]
pub struct NodeActivity {
    pub rows: Vec<ActivityRow>,
    /// Commands recorded since the node started (more than `rows` once the node's list wrapped).
    pub total: f64,
    pub error: String,
}

/// Parses the node's `/activity`. `None` when the answer is not its list.
pub fn parse_activity(body: &str) -> Option<NodeActivity> {
    let v: Value = serde_json::from_str(body).ok()?;
    if v.get("object").and_then(Value::as_str) != Some("list")
        || !v.get("data").is_some_and(Value::is_array)
    {
        return None;
    }
    let rows = list(&v, "data")
        .take(MAX_ROWS)
        .map(|e| {
            let outcome = s(e, "outcome", 16);
            ActivityRow {
                time: f(e, "time").clamp(0.0, 1e11) as i64,
                command: s(e, "command", 40),
                tool: s(e, "tool", 64),
                path: s(e, "path", 256),
                workspace: s(e, "workspace", 80),
                model: s(e, "model", 120),
                // SECURITY: an allow-list, so the view can map it to a badge tone safely (CWE-20).
                outcome: if ["ok", "refused", "failed", "forwarded"].contains(&outcome.as_str()) {
                    outcome
                } else {
                    "unknown".into()
                },
                code: s(e, "code", 40),
                ms: f(e, "ms").max(0.0),
            }
        })
        .collect();
    Some(NodeActivity {
        rows,
        total: f(&v, "total").max(0.0),
        error: String::new(),
    })
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn activity_list_is_parsed_cleaned_and_bounded() {
        assert_eq!(
            exec_args(Probe::Activity, "http://ollama:11434")
                .last()
                .unwrap(),
            "http://127.0.0.1:8081/activity?limit=200"
        );
        let body = r#"{"object":"list","total":901,"data":[
            {"time":1763350000,"command":"workspace_tool","tool":"write_file","path":"src/\u001b[2Jmain.go","workspace":"ws-1","outcome":"ok","ms":12},
            {"time":1763349990,"command":"load_model","model":"llama3.2:1b","outcome":"<script>","code":"not_found","ms":-5}]}"#;
        let a = parse_activity(body).unwrap();
        assert_eq!(a.total, 901.0);
        assert_eq!(a.rows.len(), 2);
        assert_eq!(a.rows[0].path, "src/[2Jmain.go");
        assert_eq!(a.rows[0].tool, "write_file");
        assert_eq!(a.rows[1].outcome, "unknown");
        assert_eq!(a.rows[1].ms, 0.0);
        assert_eq!(a.rows[1].model, "llama3.2:1b");
        assert!(parse_activity(r#"{"object":"error"}"#).is_none());
        assert!(parse_activity("404 page not found").is_none());
        let many = format!(
            r#"{{"object":"list","total":1,"data":[{}]}}"#,
            vec![r#"{"command":"x","outcome":"ok"}"#; 600].join(",")
        );
        assert_eq!(parse_activity(&many).unwrap().rows.len(), MAX_ROWS);
    }

    #[test]
    fn only_the_two_setup_addresses_are_asked() {
        assert_eq!(ollama_url(""), Some("http://ollama:11434"));
        assert_eq!(
            ollama_url("X=1\nP2P_NODE_OLLAMA_URL=http://ollama-guard:11434/\n"),
            Some("http://ollama-guard:11434")
        );
        // The last line wins, as in Compose.
        assert_eq!(
            ollama_url("P2P_NODE_OLLAMA_URL=http://ollama-guard:11434\nP2P_NODE_OLLAMA_URL=http://ollama:11434"),
            Some("http://ollama:11434")
        );
        // SECURITY: any other address is refused, so no other host can be reached (CWE-918).
        for bad in [
            "http://169.254.169.254",
            "http://ollama:11434@evil",
            "http://ollama:11435",
            "https://ollama:11434",
            "http://host.docker.internal:11434",
        ] {
            assert_eq!(
                ollama_url(&format!("P2P_NODE_OLLAMA_URL={bad}")),
                None,
                "{bad}"
            );
        }
    }

    #[test]
    fn exec_args_are_fixed() {
        let a = exec_args(Probe::Tags, "http://ollama:11434");
        assert_eq!(
            a,
            [
                "exec",
                "-T",
                "p2p-node",
                "wget",
                "-q",
                "-T",
                "5",
                "-O",
                "-",
                "http://ollama:11434/api/tags"
            ]
        );
        assert_eq!(
            exec_args(Probe::Status, "http://ollama:11434")
                .last()
                .unwrap(),
            "http://127.0.0.1:8081/status"
        );
        assert!(exec_args(Probe::Running, "http://ollama-guard:11434")
            .last()
            .unwrap()
            .ends_with("/api/ps"));
    }

    #[test]
    fn served_models_are_read_from_env() {
        assert_eq!(
            served_models("P2P_NODE_MODELS=qwen2.5:7b, llama3.2:3b,\n"),
            vec!["qwen2.5:7b", "llama3.2:3b"]
        );
        assert!(served_models("OTHER=1").is_empty());
    }

    #[test]
    fn status_parses_and_fails_closed() {
        let body = r#"{"peer_id":"p-1","mode":"inference","registered":true,"version":"0.9.0",
            "hardware":{"cpu_cores":16,"ram_gb":64,"gpus":[{"vendor":"nvidia","model":"RTX <b>4090</b>","vram_gb":24,
            "vram_free_gb":20,"util_pct":140,"temp_c":61}]},"loaded":["qwen2.5:7b"],"counters":{"jobs_done":5,
            "jobs_rejected":1},"active_jobs":1}"#;
        let st = parse_status(body).unwrap();
        assert_eq!(st.gpus[0].util_pct, 100.0, "clamped");
        assert_eq!(
            st.gpus[0].model, "RTX <b>4090</b>",
            "markup stays text for the view"
        );
        assert_eq!(st.counters[0].name, "jobs_done");
        assert!(st.registered && st.active_jobs == 1.0);
        assert!(
            st.upstreams.is_empty() && st.upstream_mode.is_empty(),
            "old node"
        );
        let up = parse_status(r#"{"peer_id":"p","upstream_mode":"parallel","upstreams":[
            {"name":"main","kind":"gateway","gateway_id":"gw-1","online":true,"running":1,"queued":0,"available":1},
            {"name":"orch\u001b[2J","kind":"<script>","online":false,"running":-3,"standby":true}]}"#)
        .unwrap();
        assert_eq!(up.upstream_mode, "parallel");
        assert_eq!(up.upstreams.len(), 2);
        assert_eq!(
            (up.upstreams[0].kind.as_str(), up.upstreams[0].running),
            ("gateway", 1.0)
        );
        assert_eq!(up.upstreams[1].kind, "unknown");
        assert_eq!(up.upstreams[1].running, 0.0);
        assert!(!up.upstreams[1].name.contains('\u{1b}') && up.upstreams[1].standby);
        assert!(parse_status(r#"{"peer_id":"p","upstream_mode":"x"}"#)
            .unwrap()
            .upstream_mode
            .is_empty());
        assert!(parse_status(r#"{"ok":true}"#).is_none());
        assert!(parse_status("wget: can't connect").is_none());
    }

    #[test]
    fn ollama_answers_are_bounded_and_digests_checked() {
        let models: Vec<Value> = (0..400)
            .map(|i| {
                serde_json::json!({"name": format!("m{i}\u{1b}[31m"), "size": 1000, "digest": if i == 0 { "A".repeat(64) } else { "nothex".into() },
                    "details": {"family": "qwen2", "parameter_size": "7B", "quantization_level": "Q4_K_M"}})
            })
            .collect();
        let t = parse_tags(&serde_json::json!({ "models": models }).to_string()).unwrap();
        assert_eq!(t.len(), MAX_ROWS);
        assert_eq!(t[0].digest, "a".repeat(64));
        assert_eq!(t[1].digest, "");
        assert!(!t[0].name.contains('\u{1b}'));
        assert_eq!(t[0].quantization, "Q4_K_M");
        assert!(parse_tags(r#"{"error":"x"}"#).is_none());
        let r = parse_running(r#"{"models":[{"name":"qwen2.5:7b","size":5,"size_vram":4,"expires_at":"2026-11-17T08:00:00Z"}]}"#).unwrap();
        assert_eq!(r[0].vram_bytes, 4.0);
        assert!(parse_running("[]").is_none());
    }
}
