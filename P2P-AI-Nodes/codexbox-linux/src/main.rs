//! p2p-codexbox-linux -- P2P-AI's helper around OpenAI Codex's Linux sandbox (ADR-039 M11, choice
//! O10; docs/features/codex-linux-sandbox.md).
//!
//! Usage (same contract as p2p-nativebox, so the Go runner drives both the same way):
//!   p2p-codexbox-linux exec [--accept-unfixed-bwrap] --workspace DIR [--read PATH]... [--mem-mb N]
//!                     [--cpu-s N] [--nproc N] [--nofile N] [--fsize-mb N] -- PROGRAM ARGV0 [ARGS...]
//!   p2p-codexbox-linux probe [--accept-unfixed-bwrap] --work DIR [--read PATH]...
//!   p2p-codexbox-linux version
//!
//! Internal (never called by the runner): `--sandbox-policy-cwd ...` is Codex's own sandbox stage,
//! handed to `codex_linux_sandbox::run_main` (Codex re-starts this program with those arguments,
//! first from `exec` and then inside bubblewrap); `probe-child` is the probe's test program.
//!
//! Exit codes: 126 = the sandbox could not be set up (PROGRAM did not run), 127 = PROGRAM could not
//! start, 2 = bad command line; otherwise PROGRAM's own code. Messages are fixed text on stderr
//! (CWE-117, CWE-209).
//!
//! Trust boundary: called by the Go sandbox runner with a validated job (see spec.rs).
//! Security: fail closed; Codex's stage only runs with a restricted file-system AND network
//! profile, so this program can never be used as an unconfined launcher (NIST AC-6).
//! Dependencies: see Cargo.toml.

#[cfg(target_os = "linux")]
mod bwrap;
#[cfg(target_os = "linux")]
mod linux;
#[cfg(target_os = "linux")]
mod probe;
mod spec;

use std::io::Write;

fn die(code: i32, msg: &str) -> ! {
    let _ = writeln!(std::io::stderr(), "p2p-codexbox-linux: {msg}");
    std::process::exit(code)
}

/// Removes a leading `--accept-unfixed-bwrap` (the owner's opt-in, set by the runner from its own
/// configuration, never from a job).
fn take_accept(rest: &[String]) -> (bool, &[String]) {
    match rest.first().map(String::as_str) {
        Some("--accept-unfixed-bwrap") => (true, &rest[1..]),
        _ => (false, rest),
    }
}

/// True when a Codex-stage argv carries a managed profile with restricted file system and
/// network. Only options before "--" are read.
pub fn codex_stage_restricted(args: &[String]) -> bool {
    let mut seen = false;
    let mut i = 0;
    while i < args.len() && args[i] != "--" {
        if args[i] == "--permission-profile" {
            let Some(v) = args.get(i + 1) else {
                return false;
            };
            let Ok(p) = serde_json::from_str::<serde_json::Value>(v) else {
                return false;
            };
            // SECURITY: no "disabled", no "external", no unrestricted file system, no network.
            if seen
                || p["type"] != "managed"
                || p["file_system"]["type"] != "restricted"
                || p["network"] != "restricted"
            {
                return false;
            }
            seen = true;
            i += 1;
        } else if args[i] == "--managed-network" || args[i] == "--transparent-tcp" {
            // We never ask Codex for its network proxy modes.
            return false;
        }
        i += 1;
    }
    seen
}

fn main() {
    let args: Vec<String> = std::env::args().collect();
    match args.get(1).map(String::as_str) {
        Some("exec") => cmd_exec(&args[2..]),
        #[cfg(target_os = "linux")]
        Some("probe") => {
            let (accept, rest) = take_accept(&args[2..]);
            let (rep, code) = probe::cmd(rest, accept);
            println!("{rep}");
            std::process::exit(code)
        }
        #[cfg(target_os = "linux")]
        Some("probe-child") => std::process::exit(probe::child(&args[2..])),
        Some("version") => println!(
            "p2p-codexbox-linux {} (codex rust-v0.172.0)",
            env!("CARGO_PKG_VERSION")
        ),
        #[cfg(target_os = "linux")]
        Some("--sandbox-policy-cwd") => {
            if !codex_stage_restricted(&args[1..]) {
                die(126, "the Codex stage only runs with a restricted profile");
            }
            codex_linux_sandbox::run_main()
        }
        _ => die(
            2,
            "usage: p2p-codexbox-linux exec|probe|version (see docs/commands/p2p-codexbox-linux.md)",
        ),
    }
}

/// `exec`: validate, check bubblewrap, limit, hand over to Codex. Never returns.
fn cmd_exec(rest: &[String]) -> ! {
    let (accept, rest) = take_accept(rest);
    let spec = match spec::parse_exec(rest) {
        Ok(s) => s,
        Err(e) => die(2, &e.to_string()),
    };
    #[cfg(target_os = "linux")]
    {
        let me = std::env::current_exe().unwrap_or_else(|_| die(126, "cannot find this program"));
        let cwd =
            std::env::current_dir().unwrap_or_else(|_| die(126, "cannot read the current folder"));
        let path = std::env::var("PATH").unwrap_or_default();
        if let Err(m) = linux::check_workspace(&spec.workspace) {
            die(126, m)
        }
        // SECURITY: system bubblewrap only, never Codex's bundled 0.11.2 (CVE-2026-87766).
        if let Err(m) = bwrap::choose(&path, Some(&spec.workspace), &cwd, &me, accept) {
            die(126, m)
        }
        let profile = linux::profile_json(&spec, &me).unwrap_or_else(|m| die(126, m));
        if let Err(m) = linux::apply_limits(&spec) {
            die(126, m)
        }
        let argv = linux::codex_argv(&me.display().to_string(), &spec, &profile);
        die(126, linux::exec(&argv))
    }
    #[cfg(not(target_os = "linux"))]
    {
        let _ = (accept, spec);
        die(126, "the Codex Linux sandbox only runs on Linux")
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn s(v: &[&str]) -> Vec<String> {
        v.iter().map(|x| x.to_string()).collect()
    }

    #[test]
    fn codex_stage_needs_a_restricted_profile() {
        let ok = r#"{"type":"managed","file_system":{"type":"restricted","entries":[]},"network":"restricted"}"#;
        assert!(codex_stage_restricted(&s(&[
            "--sandbox-policy-cwd",
            "/w",
            "--permission-profile",
            ok,
            "--",
            "/bin/true"
        ])));
        for bad in [
            r#"{"type":"disabled"}"#,
            r#"{"type":"external","network":"restricted"}"#,
            r#"{"type":"managed","file_system":{"type":"unrestricted"},"network":"restricted"}"#,
            r#"{"type":"managed","file_system":{"type":"restricted","entries":[]},"network":"enabled"}"#,
            "not json",
        ] {
            assert!(!codex_stage_restricted(&s(&[
                "--sandbox-policy-cwd",
                "/w",
                "--permission-profile",
                bad,
                "--",
                "/bin/true"
            ])));
        }
        // Missing, repeated, or only after "--": refused.
        assert!(!codex_stage_restricted(&s(&[
            "--sandbox-policy-cwd",
            "/w",
            "--",
            "/bin/true"
        ])));
        assert!(!codex_stage_restricted(&s(&[
            "--sandbox-policy-cwd",
            "/w",
            "--permission-profile",
            ok,
            "--permission-profile",
            ok
        ])));
        assert!(!codex_stage_restricted(&s(&[
            "--sandbox-policy-cwd",
            "/w",
            "--",
            "--permission-profile",
            ok
        ])));
        assert!(!codex_stage_restricted(&s(&[
            "--sandbox-policy-cwd",
            "/w",
            "--permission-profile",
            ok,
            "--transparent-tcp"
        ])));
    }

    #[test]
    fn accept_flag_only_in_front() {
        let a = s(&["--accept-unfixed-bwrap", "--workspace", "/w"]);
        assert_eq!(take_accept(&a), (true, &a[1..]));
        let b = s(&["--workspace", "/w", "--accept-unfixed-bwrap"]);
        assert_eq!(take_accept(&b).0, false);
    }
}
