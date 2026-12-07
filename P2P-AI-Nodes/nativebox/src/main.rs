//! p2p-nativebox -- P2P-AI's VM-free job sandbox helper (built-in native sandbox, ADR-057).
//!
//! Usage:
//!   p2p-nativebox exec --workspace DIR [--read PATH]... [--mem-mb N] [--cpu-s N] [--nproc N]
//!                      [--nofile N] [--fsize-mb N] -- PROGRAM ARGV0 [ARGS...]
//!   p2p-nativebox probe --work DIR [--read PATH]...
//!   p2p-nativebox version
//!   p2p-nativebox run      (Windows: one JSON request on stdin, one JSON result on stdout)
//!   p2p-nativebox check    (Windows: can MXC ProcessContainer serve jobs here? JSON report)
//!
//! `exec` confines this process (linux.rs) and then execs PROGRAM in place; it never returns on
//! success. Exit 126 = the sandbox could not be set up (PROGRAM did not run), 127 = PROGRAM could
//! not be started, 2 = bad command line. Messages go to stderr as fixed text (CWE-117, CWE-209).
//! `probe` prints a JSON report (probe.rs) and exits 0 only when every required check passed.
//!
//! Trust boundary: called by the Go sandbox runner with a validated job; see spec.rs.
//! Security: fail closed everywhere; no unsafe code outside linux.rs/probe.rs syscall wrappers.
//! Dependencies: see Cargo.toml.

mod cmdline;
mod contract;
#[cfg(target_os = "linux")]
mod linux;
mod probe;
mod spec;
#[cfg(windows)]
mod windows;

use std::io::Write;

fn die(code: i32, msg: &str) -> ! {
    let _ = writeln!(std::io::stderr(), "p2p-nativebox: {msg}");
    std::process::exit(code)
}

fn main() {
    let args: Vec<String> = std::env::args().collect();
    match args.get(1).map(String::as_str) {
        Some("exec") => cmd_exec(&args[2..]),
        Some("probe") => cmd_probe(&args[2..]),
        #[cfg(target_os = "linux")]
        Some("probe-child") => std::process::exit(probe::child(&args[2..])),
        #[cfg(windows)]
        Some("run") => std::process::exit(windows::cmd_run()),
        #[cfg(windows)]
        Some("check") => std::process::exit(windows::cmd_check()),
        Some("version") => {
            println!("p2p-nativebox {}", env!("CARGO_PKG_VERSION"));
        }
        _ => die(
            2,
            "usage: p2p-nativebox exec|probe|run|check|version (see docs/commands/p2p-nativebox.md)",
        ),
    }
}

/// `exec`: validate, confine, exec. Never returns.
fn cmd_exec(rest: &[String]) -> ! {
    #[allow(unused_mut)]
    let mut spec = match spec::parse_exec(rest) {
        Ok(s) => s,
        Err(e) => die(2, &e.to_string()),
    };
    #[cfg(target_os = "linux")]
    {
        // The probe child is this same program; it gets the confinement summary as an extra argument
        // (job programs never do: their argv stays exactly what the job asked for).
        let me = std::env::current_exe().ok();
        let is_probe = spec.argv.get(1).map(String::as_str) == Some("probe-child")
            && me.as_deref() == Some(spec.program.as_path());
        match linux::confine(&spec) {
            Ok(c) => {
                if is_probe {
                    spec.argv
                        .push(serde_json::to_string(&c).unwrap_or_default());
                }
            }
            // SECURITY: fail closed, the program never runs unconfined (exit 126).
            Err(msg) => die(126, msg),
        }
        let msg = linux::exec(&spec);
        die(127, msg)
    }
    #[cfg(not(target_os = "linux"))]
    {
        let _ = &mut spec;
        die(126, "no native sandbox backend for this system yet")
    }
}

/// `probe`: run the end-to-end checks and print the report.
fn cmd_probe(rest: &[String]) -> ! {
    let mut work: Option<String> = None;
    let mut reads: Vec<String> = Vec::new();
    let mut i = 0;
    while i < rest.len() {
        let v = rest
            .get(i + 1)
            .unwrap_or_else(|| die(2, "an option is missing its value"));
        match rest[i].as_str() {
            "--work" if work.is_none() => {
                work = Some(
                    spec::check_path(v)
                        .unwrap_or_else(|e| die(2, &e.to_string()))
                        .display()
                        .to_string(),
                )
            }
            "--read" if reads.len() < spec::MAX_READ_ROOTS => reads.push(
                spec::check_path(v)
                    .unwrap_or_else(|e| die(2, &e.to_string()))
                    .display()
                    .to_string(),
            ),
            _ => die(2, "probe takes --work DIR and optional --read PATH options"),
        }
        i += 2;
    }
    let work = work.unwrap_or_else(|| die(2, "--work is required"));
    let (rep, code) = probe::run(&work, &reads);
    println!(
        "{}",
        serde_json::to_string(&rep).unwrap_or_else(|_| "{\"ok\":false}".into())
    );
    std::process::exit(code)
}
