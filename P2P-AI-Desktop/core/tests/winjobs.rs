//! Tests for core/src/winjobs.rs (ADR-037 P2: Windows jobs on this computer through the Codex sandbox).
//!
//! Purpose: the pure parts the Tauri shell relies on, on every OS (no Windows needed): the helper's answers are read
//! strictly (unknown backends dropped, junk refused), the action allow-list maps to fixed arguments, and the runner's
//! settings are fixed, loopback-only, codex-elevated-only and refused when the setup did not ask for them.
//! Security exercised: CWE-20 (allow-lists), CWE-78/88 (fixed arguments), CWE-117 (cleaned text), NIST AC-6
//! (never codex-restricted), NIST SC-7 (loopback only).

use p2p_desktop_core::winjobs::*;
use std::path::{Path, PathBuf};
use std::sync::atomic::{AtomicU32, Ordering};

/// A throw-away folder removed on drop (the crate has no tempfile dependency; the standard library is enough).
struct Tmp(PathBuf);
impl Tmp {
    fn new() -> Tmp {
        static N: AtomicU32 = AtomicU32::new(0);
        let p = std::env::temp_dir().join(format!(
            "p2p-winjobs-{}-{}",
            std::process::id(),
            N.fetch_add(1, Ordering::SeqCst)
        ));
        std::fs::create_dir_all(&p).unwrap();
        Tmp(p)
    }
    fn path(&self) -> &Path {
        &self.0
    }
}
impl Drop for Tmp {
    fn drop(&mut self) {
        let _ = std::fs::remove_dir_all(&self.0);
    }
}

fn setup_with_key() -> Tmp {
    let d = Tmp::new();
    std::fs::create_dir_all(d.path().join("gateway")).unwrap();
    std::fs::write(
        d.path().join("gateway").join("gateway_public_key_hex"),
        "a".repeat(64),
    )
    .unwrap();
    d
}

const ENV: &str = "P2P_GATEWAY_ID=volunteer-gw\nP2P_WINDOWS_JOBS=codex-elevated\nP2P_WINDOWS_HOST_RUNNER_PORT=7400\n";

#[test]
fn actions_map_to_fixed_arguments_only() {
    assert_eq!(action_args("check"), Some(&["--check"][..]));
    assert_eq!(action_args("setup"), Some(&["--setup"][..]));
    assert_eq!(
        action_args("uninstall"),
        Some(&["--uninstall", "--yes"][..])
    );
    for bad in [
        "",
        "--setup",
        "uninstall --yes",
        "install-netblock",
        "Setup",
        "check;calc",
    ] {
        assert_eq!(action_args(bad), None, "{bad}");
    }
    for a in ACTIONS {
        assert!(action_args(a).is_some());
    }
}

#[test]
fn check_answer_is_read_strictly() {
    let c = parse_check(r#"{"version":1,"codex":"rust-v0.172.0","os":"windows","backends":["codex-elevated","codex-restricted","appcontainer","vm"],"setup_complete":true}"#).unwrap();
    assert_eq!(c.codex, "rust-v0.172.0");
    assert!(c.setup_complete);
    // SECURITY: only the helper's two backends survive (CWE-20).
    assert_eq!(c.backends, vec!["codex-elevated", "codex-restricted"]);
    let c = parse_check(r#"{"codex":"x\u001b[31m","backends":[],"setup_complete":"yes"}"#).unwrap();
    assert!(!c.setup_complete, "only a JSON true counts");
    assert_eq!(c.codex, "x[31m", "control characters removed (CWE-117)");
    assert!(parse_check("not json").is_none());
    assert!(
        parse_check(r#"{"codex":"x"}"#).is_none(),
        "no backends list: not the helper's answer"
    );
    assert!(parse_check(&" ".repeat(MAX_ANSWER + 1)).is_none());
}

#[test]
fn action_result_is_read_strictly() {
    assert_eq!(parse_result(r#"{"version":1,"ok":true}"#), Ok(()));
    assert_eq!(
        parse_result(
            r#"{"version":1,"ok":false,"error":"setup_required","message":"run --setup again"}"#
        ),
        Err("run --setup again".to_string())
    );
    assert_eq!(
        parse_result(r#"{"ok":false,"error":"unsupported_os"}"#),
        Err("unsupported_os".to_string())
    );
    assert!(parse_result("").unwrap_err().contains("no answer"));
    assert!(parse_result(r#"{"ok":"true"}"#).is_err());
}

#[test]
fn runner_settings_are_fixed_and_loopback_only() {
    let d = setup_with_key();
    let work = if cfg!(windows) {
        Path::new(r"C:\work")
    } else {
        Path::new("/work")
    };
    let env = runner_env(d.path(), ENV, work).unwrap();
    let get = |k: &str| {
        env.iter()
            .find(|(n, _)| *n == k)
            .map(|(_, v)| v.clone())
            .unwrap()
    };
    assert_eq!(get("P2P_SANDBOX_GATEWAY_ID"), "volunteer-gw");
    assert_eq!(get("P2P_SANDBOX_BACKEND"), "codex-elevated");
    assert_eq!(get("P2P_SANDBOX_LISTEN"), "127.0.0.1:7400");
    assert!(get("P2P_SANDBOX_CODEX_HELPER").ends_with("p2p-winbox-codex.exe"));
    assert!(get("P2P_SANDBOX_GATEWAY_PUBKEY_FILE").ends_with("gateway_public_key_hex"));
    // Every key is a P2P_SANDBOX_ setting and none appears twice.
    let mut names: Vec<_> = env.iter().map(|(n, _)| *n).collect();
    assert!(names.iter().all(|n| n.starts_with("P2P_SANDBOX_")));
    names.sort();
    names.dedup();
    assert_eq!(names.len(), env.len());
}

#[test]
fn runner_settings_refused_when_not_asked_or_unsafe() {
    let d = setup_with_key();
    let work = if cfg!(windows) {
        Path::new(r"C:\work")
    } else {
        Path::new("/work")
    };
    // Not asked for (vm, missing, or codex-restricted, which never serves gateway work: NIST AC-6).
    for jobs in ["vm", "", "codex-restricted", "appcontainer"] {
        let env = format!("P2P_GATEWAY_ID=gw\nP2P_WINDOWS_JOBS={jobs}\n");
        assert!(runner_env(d.path(), &env, work).is_err(), "{jobs}");
    }
    // A bad gateway id or port fails closed.
    for env in [
        "P2P_WINDOWS_JOBS=codex-elevated\n",
        "P2P_WINDOWS_JOBS=codex-elevated\nP2P_GATEWAY_ID=gw x\n",
        "P2P_WINDOWS_JOBS=codex-elevated\nP2P_GATEWAY_ID=gw\nP2P_WINDOWS_HOST_RUNNER_PORT=80\n",
        "P2P_WINDOWS_JOBS=codex-elevated\nP2P_GATEWAY_ID=gw\nP2P_WINDOWS_HOST_RUNNER_PORT=+7400\n",
        "P2P_WINDOWS_JOBS=codex-elevated\nP2P_GATEWAY_ID=gw\nP2P_WINDOWS_HOST_RUNNER_PORT=70000\n",
    ] {
        assert!(runner_env(d.path(), env, work).is_err(), "{env}");
    }
    // A relative work folder, or no gateway key yet.
    assert!(runner_env(d.path(), ENV, Path::new("work")).is_err());
    let empty = Tmp::new();
    assert!(runner_env(empty.path(), ENV, work)
        .unwrap_err()
        .contains("public key"));
}

#[test]
fn port_defaults_and_info() {
    assert_eq!(port("").unwrap(), DEFAULT_PORT);
    assert_eq!(port("P2P_WINDOWS_HOST_RUNNER_PORT=7401").unwrap(), 7401);
    assert_eq!(
        port("P2P_WINDOWS_HOST_RUNNER_PORT=7401\nP2P_WINDOWS_HOST_RUNNER_PORT=7402").unwrap(),
        7402
    );
    let d = setup_with_key();
    let i = info(d.path(), ENV);
    assert!(i.wanted && !i.programs_found && i.check.is_none() && i.log.is_empty());
    std::fs::create_dir_all(d.path().join(BIN_DIR)).unwrap();
    std::fs::write(runner(d.path()), b"MZ").unwrap();
    std::fs::write(helper(d.path()), b"MZ").unwrap();
    let log: String = (0..30).map(|n| format!("line {n}\n")).collect();
    std::fs::write(runner_log(d.path()), log).unwrap();
    let i = info(d.path(), ENV);
    assert!(i.programs_found);
    assert_eq!(i.log.len(), 12);
    assert_eq!(i.log.last().unwrap(), "line 29");
    assert!(!info(d.path(), "P2P_WINDOWS_JOBS=vm").wanted);
}

/// The runner's gateway key: only one 64 lowercase hex key is accepted, and an own gateway (role both) is told apart
/// from a remote one, so the app knows when to copy the key from the running gateway (PC click-through 2026-11-30).
#[test]
fn gateway_key_is_checked_and_own_gateway_found() {
    let d = setup_with_key();
    assert!(key_ok(d.path()));
    assert!(key_file(d.path()).ends_with("gateway_public_key_hex"));
    // Whitespace around one key is fine (setup writes a newline); anything else is refused (CWE-20).
    for (text, good) in [
        (format!("{}\r\n", "b".repeat(64)), true),
        ("B".repeat(64), false),
        ("a".repeat(63), false),
        ("a".repeat(65), false),
        (format!("{} {}", "a".repeat(32), "a".repeat(32)), false),
        (String::new(), false),
    ] {
        std::fs::write(key_file(d.path()), &text).unwrap();
        assert_eq!(key_ok(d.path()), good, "{text:?}");
    }
    let empty = Tmp::new();
    assert!(!key_ok(empty.path()));
    assert!(own_gateway(
        "P2P_GATEWAY_PUBKEY_PATH=/keys/gateway_public_key_hex\n"
    ));
    assert!(!own_gateway(
        "P2P_GATEWAY_PUBKEY_PATH=/gateway/gateway_public_key_hex\n"
    ));
    assert!(!own_gateway(""));
}
