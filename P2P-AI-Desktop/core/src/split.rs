//! split -- the desktop app's side of "Split a big model across my GPUs" (setup.sh --split-model; split sessions,
//! docs/features/split-sessions.md "From the desktop app").
//!
//! Purpose: setup prepares the split helper once (`p2psplit init` writes `split/state.json`); while the app is open
//! it keeps `p2psplit run` going, which starts the two native stages. This module says whether this setup has a split
//! model and what it is ([`info`]), where the helper program is ([`helper`]) and the fixed arguments it is started
//! with ([`run_args`]). The Tauri shell owns the running process (start, stop, stop on exit).
//!
//! Inputs and trust boundaries: files in the setup folder the person picked. `split/state.json` and the helper's logs
//! are treated as untrusted text: bounded reads, only known fields, every string cut and stripped of control
//! characters before the webview sees it (CWE-20, CWE-117, CWE-400); the view renders text only (CWE-79).
//! Security: the helper is only ever `<setup>/split-bin/p2psplit[.exe]`, never a PATH lookup or a value from the
//! webview (CWE-426, CWE-73); its arguments are a fixed list with the setup folder (CWE-78, CWE-88). Nothing here
//! reads a key: the logs hold none (the stage programs and p2pshard never log prompts, plans or keys).
//! Dependencies: serde and serde_json (already in the crate); [`crate::observe::clean`].

use crate::observe::clean;
use serde::Serialize;
use serde_json::Value;
use std::ffi::OsString;
use std::io::Read;
use std::path::{Path, PathBuf};

/// Largest state file and log read (the logs keep only their end).
const MAX_STATE: u64 = 64 * 1024;
const MAX_LOG: u64 = 256 * 1024;
/// Log lines shown per program.
const LOG_LINES: usize = 12;

/// What the Models page shows about the split model.
#[derive(Debug, Clone, Default, PartialEq, Serialize)]
pub struct SplitInfo {
    /// `split/state.json` exists and is readable: setup ran with --split-model.
    pub configured: bool,
    /// `split-bin/p2psplit` is there.
    pub helper_found: bool,
    pub model_name: String,
    pub arch: String,
    pub layers: u64,
    pub split: u64,
    pub backend: String,
    pub head_gpu: u64,
    pub tail_gpu: u64,
    pub model_bytes: u64,
    /// The stage engine chosen at init (ADR-038 E5): "auto", "cpp" or "nexus" (empty state field = "auto").
    pub engine: String,
    /// The engine the helper used at its last start (`split/run.json`), "cpp" or "nexus"; empty before the first
    /// start. Allow-listed here, so the page never shows other text from the file.
    pub last_engine: String,
    /// Why the helper chose `last_engine` (fixed helper text, cleaned and bounded).
    pub last_engine_reason: String,
    /// The last lines of the helper's, the tail's and p2pshard's logs, cleaned.
    pub helper_log: Vec<String>,
    pub tail_log: Vec<String>,
    pub head_log: Vec<String>,
}

/// The helper program of this setup: `<setup>/split-bin/p2psplit` (`.exe` on Windows).
pub fn helper(setup: &Path) -> PathBuf {
    let name = if cfg!(windows) {
        "p2psplit.exe"
    } else {
        "p2psplit"
    };
    setup.join("split-bin").join(name)
}

/// The helper's log file, in the owner-only `split/logs` folder.
pub fn helper_log(setup: &Path) -> PathBuf {
    setup.join("split").join("logs").join("helper.log")
}

/// `p2psplit run --setup <setup> --bin <setup>/split-bin`.
pub fn run_args(setup: &Path) -> Vec<OsString> {
    vec![
        "run".into(),
        "--setup".into(),
        setup.as_os_str().to_owned(),
        "--bin".into(),
        setup.join("split-bin").into_os_string(),
    ]
}

/// Reads at most `max` bytes from the end of a regular file.
fn read_tail(p: &Path, max: u64) -> Option<String> {
    use std::io::{Seek, SeekFrom};
    let mut f = std::fs::File::open(p).ok()?;
    let meta = f.metadata().ok()?;
    if !meta.is_file() {
        return None;
    }
    let len = meta.len();
    if len > max {
        f.seek(SeekFrom::Start(len - max)).ok()?;
    }
    let mut buf = Vec::new();
    f.take(max).read_to_end(&mut buf).ok()?;
    Some(String::from_utf8_lossy(&buf).into_owned())
}

/// The last `LOG_LINES` non-empty lines of a log, each cut to 300 characters without control characters.
pub fn log_lines(text: &str) -> Vec<String> {
    let lines: Vec<String> = text
        .lines()
        .map(|l| clean(l.trim(), 300))
        .filter(|l| !l.is_empty())
        .collect();
    lines[lines.len().saturating_sub(LOG_LINES)..].to_vec()
}

fn num(v: &Value, k: &str) -> u64 {
    v.get(k).and_then(Value::as_u64).unwrap_or(0)
}

fn text(v: &Value, k: &str, n: usize) -> String {
    v.get(k)
        .and_then(Value::as_str)
        .map(|s| clean(s, n))
        .unwrap_or_default()
}

/// What this setup's split model is, from its files. Never fails: a missing or damaged state is `configured: false`.
pub fn info(setup: &Path) -> SplitInfo {
    let mut out = SplitInfo {
        helper_found: helper(setup).is_file(),
        ..Default::default()
    };
    let state = setup.join("split").join("state.json");
    let Some(raw) = std::fs::metadata(&state)
        .ok()
        .filter(|m| m.is_file() && m.len() <= MAX_STATE)
        .and_then(|_| std::fs::read_to_string(&state).ok())
    else {
        return out;
    };
    let Ok(v) = serde_json::from_str::<Value>(&raw) else {
        return out;
    };
    if v.get("schema").and_then(Value::as_str) != Some("p2p-split-local/1") {
        return out;
    }
    out.configured = true;
    out.model_name = text(&v, "model_name", 256);
    out.arch = text(&v, "arch", 64);
    out.backend = text(&v, "backend", 16);
    out.layers = num(&v, "layers");
    out.split = num(&v, "split");
    out.head_gpu = num(&v, "head_gpu");
    out.tail_gpu = num(&v, "tail_gpu");
    out.model_bytes = num(&v, "model_bytes");
    // SECURITY: closed allow-lists for the engine words (CWE-20); anything else shows as the default.
    out.engine = match text(&v, "engine", 8).as_str() {
        e @ ("cpp" | "nexus") => e.to_string(),
        _ => "auto".to_string(),
    };
    let run = setup.join("split").join("run.json");
    if let Some(r) = std::fs::metadata(&run)
        .ok()
        .filter(|m| m.is_file() && m.len() <= 4096)
        .and_then(|_| std::fs::read_to_string(&run).ok())
        .and_then(|raw| serde_json::from_str::<Value>(&raw).ok())
    {
        if let e @ ("cpp" | "nexus") = text(&r, "engine", 8).as_str() {
            out.last_engine = e.to_string();
            out.last_engine_reason = text(&r, "reason", 160);
        }
    }
    let logs = setup.join("split").join("logs");
    out.helper_log = read_tail(&logs.join("helper.log"), MAX_LOG)
        .map(|t| log_lines(&t))
        .unwrap_or_default();
    out.tail_log = read_tail(&logs.join("tail.log"), MAX_LOG)
        .map(|t| log_lines(&t))
        .unwrap_or_default();
    out.head_log = read_tail(&logs.join("p2pshard.log"), MAX_LOG)
        .map(|t| log_lines(&t))
        .unwrap_or_default();
    out
}
