//! winjobs -- the desktop app's side of "Windows jobs run in: this computer, Codex sandbox" (setup.sh --windows-jobs
//! codex-elevated; ADR-036, ADR-037 P2; docs/features/desktop-config-gateway-sandbox.md section 2.3).
//!
//! Purpose: with that choice, setup adds a second node (`<name>-winhost`) whose runner is a Windows program on this
//! computer, `p2psandbox.exe` with `P2P_SANDBOX_BACKEND=codex-elevated`, reached on 127.0.0.1 through Docker Desktop
//! (compose.windows-host.yml). This module knows where the programs are ([`runner`], [`helper`]), what the helper's
//! `--check` answer means ([`parse_check`]), the fixed arguments of the three helper actions ([`action_args`]), how a
//! helper answer reads ([`parse_result`]) and the fixed settings the runner is started with ([`runner_env`]). The
//! Tauri shell owns the running process (start, stop, stop on exit), as it does for the split helper.
//!
//! Inputs and trust boundaries: the setup folder's `.env` (written by setup.sh, but a file on disk: every value is
//! checked again here), the helper's JSON output (a local program, treated as untrusted text: size-capped, only
//! known fields, allow-listed values, control characters removed; CWE-20, CWE-117, CWE-400) and the action name from
//! the webview (an allow-list of three names; CWE-78, CWE-88).
//!
//! Security controls:
//!   * Programs only from `<setup>/winbox-bin/` with fixed names, never a PATH lookup or a webview value (CWE-426,
//!     CWE-73); arguments are fixed lists (CWE-78, CWE-88).
//!   * The runner listens on 127.0.0.1 only; the port is 1024-65535 from `.env`, else 7400 (NIST SC-7).
//!   * The runner gets `codex-elevated` only: `codex-restricted` does not limit reads or network and gateways never
//!     send it work (ADR-036, NIST AC-6); `p2psandbox.exe` refuses it too.
//!   * The gateway id is checked against setup's own name rule and the public key must be the setup's own file, so
//!     the runner trusts exactly the gateway this setup joined (CWE-345 is enforced by the runner on every job).
//!   * Elevation only through the helper's own UAC prompt (`--setup`, `--uninstall --yes`), never stored or passed
//!     credentials (NIST AC-6, CWE-250).
//!
//! Dependencies: serde and serde_json (already in the crate), [`crate::observe::clean`].

use crate::observe::clean;
use serde::Serialize;
use serde_json::Value;
use std::path::{Path, PathBuf};

/// The folder of the setup that holds the Windows programs (git-ignored; filled by the person or a release).
pub const BIN_DIR: &str = "winbox-bin";
/// The runner's port when `.env` names none (compose.windows-host.yml uses the same default).
pub const DEFAULT_PORT: u16 = 7400;
/// The helper actions the webview may ask for. SECURITY: allow-list (CWE-20).
pub const ACTIONS: [&str; 3] = ["check", "setup", "uninstall"];
/// Longest helper answer read. SECURITY: bounds memory (CWE-400).
pub const MAX_ANSWER: usize = 64 * 1024;
/// The only backends a `--check` answer may name (contract of p2p-winbox-codex, ADR-036).
const KNOWN_BACKENDS: [&str; 2] = ["codex-elevated", "codex-restricted"];

/// `<setup>/winbox-bin/p2psandbox.exe`: the Windows sandbox runner.
pub fn runner(setup: &Path) -> PathBuf {
    setup.join(BIN_DIR).join("p2psandbox.exe")
}

/// `<setup>/winbox-bin/p2p-winbox-codex.exe`: the Codex helper (Codex's two programs sit beside it).
pub fn helper(setup: &Path) -> PathBuf {
    setup.join(BIN_DIR).join("p2p-winbox-codex.exe")
}

/// `<setup>/winbox-bin/runner.log`: where the runner writes its log and start-up refusals.
pub fn runner_log(setup: &Path) -> PathBuf {
    setup.join(BIN_DIR).join("runner.log")
}

/// The fixed arguments of a helper action, or None for a name not on the allow-list.
///
/// Security: the webview sends a name only; the arguments are constants (CWE-78, CWE-88). `--uninstall` needs the
/// literal `--yes`, which only this mapping adds after the person confirmed in the app.
pub fn action_args(action: &str) -> Option<&'static [&'static str]> {
    match action {
        "check" => Some(&["--check"]),
        "setup" => Some(&["--setup"]),
        "uninstall" => Some(&["--uninstall", "--yes"]),
        _ => None,
    }
}

/// What the helper's `--check` says about this computer.
#[derive(Debug, Clone, Default, PartialEq, Eq, Serialize)]
pub struct CodexCheck {
    /// The Codex tag the helper was built from, such as `rust-v0.172.0` (cleaned, at most 40 characters).
    pub codex: String,
    /// The one-time elevated setup is done (accounts, firewall, WFP block).
    pub setup_complete: bool,
    /// The backends the helper can serve now, from the allow-list only.
    pub backends: Vec<String>,
}

/// Reads the helper's `--check` JSON. None when it is not the helper's answer.
///
/// Security: untrusted text (CWE-20): size-capped, only three fields, backends allow-listed, the tag cut and
/// stripped of control characters before the webview shows it as text (CWE-117, CWE-79).
pub fn parse_check(stdout: &str) -> Option<CodexCheck> {
    if stdout.len() > MAX_ANSWER {
        return None;
    }
    let v: Value = serde_json::from_str(stdout.trim()).ok()?;
    let backends = v
        .get("backends")?
        .as_array()?
        .iter()
        .filter_map(Value::as_str)
        .filter(|b| KNOWN_BACKENDS.contains(b))
        .map(str::to_string)
        .collect();
    Some(CodexCheck {
        codex: clean(v.get("codex").and_then(Value::as_str).unwrap_or(""), 40),
        setup_complete: v.get("setup_complete").and_then(Value::as_bool) == Some(true),
        backends,
    })
}

/// Reads the helper's answer to `--setup` or `--uninstall --yes`: Ok on `{"ok": true}`, else the helper's short
/// reason (its `error` code and `message`, cleaned), or a fixed text when there is none.
///
/// Security: the helper writes library errors to stderr, never to this JSON, so no local path reaches the page; the
/// text is still cut and cleaned (CWE-209, CWE-117).
pub fn parse_result(stdout: &str) -> Result<(), String> {
    let v: Option<Value> = (stdout.len() <= MAX_ANSWER)
        .then(|| serde_json::from_str(stdout.trim()).ok())
        .flatten();
    match v {
        Some(v) if v.get("ok").and_then(Value::as_bool) == Some(true) => Ok(()),
        Some(v) => {
            let code = clean(v.get("error").and_then(Value::as_str).unwrap_or(""), 40);
            let msg = clean(v.get("message").and_then(Value::as_str).unwrap_or(""), 300);
            Err(match (code.is_empty(), msg.is_empty()) {
                (true, true) => "the Codex helper did not finish".to_string(),
                (false, true) => code,
                (_, false) => msg,
            })
        }
        None => Err(
            "the Codex helper gave no answer (was the administrator prompt declined?)".to_string(),
        ),
    }
}

/// The last value of `key=` in a `.env` text (later lines win, as in Compose), without quotes.
fn env_value<'a>(env: &'a str, key: &str) -> Option<&'a str> {
    let prefix = format!("{key}=");
    env.lines()
        .rev()
        .find_map(|l| l.trim().strip_prefix(prefix.as_str()))
        .map(|v| v.trim().trim_matches('"'))
}

/// True for setup's name rule (`name_re`): 1-64 of A-Z a-z 0-9 . _ -.
fn name_ok(s: &str) -> bool {
    !s.is_empty()
        && s.len() <= 64
        && s.bytes()
            .all(|b| b.is_ascii_alphanumeric() || b == b'.' || b == b'_' || b == b'-')
}

/// The gateway's public key file the runner checks job signatures with: `gateway/gateway_public_key_hex`.
pub fn key_file(setup: &Path) -> PathBuf {
    setup.join("gateway").join("gateway_public_key_hex")
}

/// True when this setup runs its own gateway (role both): its node reads the key from the gateway's volume
/// (`P2P_GATEWAY_PUBKEY_PATH=/keys/...`), so `gateway/` has no copy until setup or the app copies it from the
/// running gateway. A node of a remote gateway already has the key there from `--pubkey`.
pub fn own_gateway(env: &str) -> bool {
    env_value(env, "P2P_GATEWAY_PUBKEY_PATH") == Some("/keys/gateway_public_key_hex")
}

/// True when `gateway/gateway_public_key_hex` holds one public key: 64 lowercase hex characters (whitespace around
/// it ignored). Security: a short read (at most 256 bytes) and a strict format, so a wrong or odd file is reported
/// instead of handed to the runner (CWE-20, CWE-345).
pub fn key_ok(setup: &Path) -> bool {
    use std::io::Read;
    let mut text = String::new();
    let Ok(f) = std::fs::File::open(key_file(setup)) else {
        return false;
    };
    if f.take(256).read_to_string(&mut text).is_err() {
        return false;
    }
    let k = text.trim();
    k.len() == 64
        && k.bytes()
            .all(|b| b.is_ascii_digit() || (b'a'..=b'f').contains(&b))
}

/// True when this setup asked for Windows jobs on this computer (`P2P_WINDOWS_JOBS=codex-elevated`).
pub fn wanted(env: &str) -> bool {
    env_value(env, "P2P_WINDOWS_JOBS") == Some("codex-elevated")
}

/// The runner's port: `P2P_WINDOWS_HOST_RUNNER_PORT` when it is 1024-65535, [`DEFAULT_PORT`] when unset; an invalid
/// value is an error rather than a silent default, so the runner and the bridge never disagree (fail closed).
pub fn port(env: &str) -> Result<u16, String> {
    match env_value(env, "P2P_WINDOWS_HOST_RUNNER_PORT") {
        None | Some("") => Ok(DEFAULT_PORT),
        Some(v) => match v.parse::<u16>() {
            Ok(p) if p >= 1024 && v.bytes().all(|b| b.is_ascii_digit()) => Ok(p),
            _ => Err("P2P_WINDOWS_HOST_RUNNER_PORT in .env must be 1024-65535".to_string()),
        },
    }
}

/// The settings `p2psandbox.exe` is started with for this setup, in a fixed order.
///
/// `work_dir` is the runner's workspace root (the shell passes `%LOCALAPPDATA%\P2P-AI\codex-work`); it must be
/// absolute. Errors are short sentences for the page.
///
/// Security: only these keys are set (the shell also removes every inherited `P2P_SANDBOX_*`, CWE-526); the backend
/// is always `codex-elevated` (NIST AC-6); the listen address is always loopback (NIST SC-7); the gateway id and the
/// key file are this setup's own (CWE-345); the helper path is the setup's fixed file (CWE-426).
pub fn runner_env(
    setup: &Path,
    env: &str,
    work_dir: &Path,
) -> Result<Vec<(&'static str, String)>, String> {
    if !wanted(env) {
        return Err("this setup does not run Windows jobs on this computer: choose \"This computer, Codex sandbox\" under Windows jobs and Set up again".into());
    }
    let id = env_value(env, "P2P_GATEWAY_ID").unwrap_or("");
    if !name_ok(id) {
        return Err("P2P_GATEWAY_ID in .env is missing or not a valid gateway id".into());
    }
    let key = key_file(setup);
    if !key_ok(setup) {
        return Err("the gateway's public key is not in gateway/ yet: Start the setup, then Start runner again".into());
    }
    if !work_dir.is_absolute() {
        return Err("the runner's work folder must be an absolute path".into());
    }
    let port = port(env)?;
    let text = |p: &Path| p.to_string_lossy().into_owned();
    Ok(vec![
        ("P2P_SANDBOX_GATEWAY_ID", id.to_string()),
        ("P2P_SANDBOX_GATEWAY_PUBKEY_FILE", text(&key)),
        ("P2P_SANDBOX_BACKEND", "codex-elevated".to_string()),
        ("P2P_SANDBOX_CODEX_HELPER", text(&helper(setup))),
        ("P2P_SANDBOX_WORK_DIR", text(work_dir)),
        ("P2P_SANDBOX_LISTEN", format!("127.0.0.1:{port}")),
        ("P2P_SANDBOX_LOG_FILE", text(&runner_log(setup))),
    ])
}

/// What the Setup page shows in "Windows jobs on this computer".
#[derive(Debug, Clone, Default, PartialEq, Eq, Serialize)]
pub struct WinJobsInfo {
    /// The setup asked for it (`P2P_WINDOWS_JOBS=codex-elevated`).
    pub wanted: bool,
    /// This app runs on Windows (the only place the runner works).
    pub windows: bool,
    /// `winbox-bin/p2psandbox.exe` and `winbox-bin/p2p-winbox-codex.exe` are there.
    pub programs_found: bool,
    /// The runner's loopback port.
    pub port: u16,
    /// The helper's `--check` answer, when it was asked and answered.
    pub check: Option<CodexCheck>,
    /// The last lines of the runner's log, cleaned.
    pub log: Vec<String>,
}

/// Longest runner log read (only its end is kept) and lines shown.
const MAX_LOG: u64 = 128 * 1024;
const LOG_LINES: usize = 12;

/// The last [`LOG_LINES`] lines of the runner's log, each cut and stripped of control characters (CWE-117).
pub fn log_tail(setup: &Path) -> Vec<String> {
    use std::io::{Read, Seek, SeekFrom};
    let Ok(mut f) = std::fs::File::open(runner_log(setup)) else {
        return Vec::new();
    };
    let len = f.metadata().map(|m| m.len()).unwrap_or(0);
    if len > MAX_LOG {
        let _ = f.seek(SeekFrom::Start(len - MAX_LOG));
    }
    let mut buf = Vec::new();
    let _ = f.take(MAX_LOG).read_to_end(&mut buf);
    let text = String::from_utf8_lossy(&buf);
    let lines: Vec<&str> = text.lines().filter(|l| !l.trim().is_empty()).collect();
    lines[lines.len().saturating_sub(LOG_LINES)..]
        .iter()
        .map(|l| clean(l, 300))
        .collect()
}

/// Everything but the helper's answer, which the shell adds after running `--check`.
pub fn info(setup: &Path, env: &str) -> WinJobsInfo {
    WinJobsInfo {
        wanted: wanted(env),
        windows: cfg!(windows),
        programs_found: runner(setup).is_file() && helper(setup).is_file(),
        port: port(env).unwrap_or(DEFAULT_PORT),
        check: None,
        log: log_tail(setup),
    }
}
