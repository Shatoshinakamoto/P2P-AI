//! probe.rs -- `p2p-codexbox-linux probe`: prove the Codex sandbox end to end, report as JSON.
//!
//! Purpose: the runner runs this at every start and only offers the `codex-linux` backend to a
//! gateway when every required check passes (fail closed, NIST CA-7, SI-6). Same report shape as
//! `p2p-nativebox probe` (ok, backend, version, confinement, checks, error), so the Go runner reads
//! both with one type.
//!
//! How it works: the parent makes a scratch folder with a workspace and a "secret" folder beside
//! it, opens a TCP listener on 127.0.0.1, then starts itself through the real `exec` path (the same
//! path every job step takes: bubblewrap check, limits, Codex sandbox) in `probe-child` mode. The
//! child tries forbidden and allowed actions and prints what happened as JSON; the parent compares.
//!
//! Inputs / trust: `--work` and `--read` from the runner. Output: one JSON object; exit 0 = ok,
//! 1 = a required check failed, 2 = bad use.
//! Security: child output bounded to 64 KiB and parsed as JSON (CWE-400); fixed messages (CWE-117);
//! a 60 s limit on the child.
//! Dependencies: serde_json, standard library.

use crate::bwrap;
use crate::spec;
use serde::{Deserialize, Serialize};
use std::io::{Read, Write};
use std::os::unix::fs::PermissionsExt;
use std::process::{Command, Stdio};
use std::time::{Duration, Instant};

/// Read roots when the runner gives none (same list as p2p-nativebox).
pub const DEFAULT_READ_ROOTS: &[&str] = &[
    "/usr",
    "/bin",
    "/sbin",
    "/lib",
    "/lib64",
    "/lib32",
    "/etc/ld.so.cache",
    "/etc/ld.so.conf",
    "/etc/ld.so.conf.d",
    "/etc/alternatives",
    "/etc/ssl",
    "/etc/ca-certificates",
    "/etc/passwd",
    "/etc/group",
    "/etc/localtime",
    "/etc/timezone",
    "/etc/nsswitch.conf",
    "/etc/hosts",
    "/etc/os-release",
    "/etc/gitconfig",
    "/proc",
    "/sys/devices/system/cpu",
];

/// One check's result.
#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct Check {
    pub name: String,
    pub ok: bool,
    pub required: bool,
}

fn report(ok: bool, conf: serde_json::Value, checks: Vec<Check>, err: Option<&str>) -> String {
    serde_json::json!({
        "ok": ok, "backend": "codex-linux", "version": env!("CARGO_PKG_VERSION"),
        "confinement": conf, "checks": checks, "error": err
    })
    .to_string()
}

/// `probe [--work DIR] [--read PATH]...` (after the accept flag was taken off).
pub fn cmd(rest: &[String], accept: bool) -> (String, i32) {
    let mut work: Option<String> = None;
    let mut reads: Vec<String> = Vec::new();
    let mut i = 0;
    while i < rest.len() {
        let Some(v) = rest.get(i + 1) else {
            return (
                report(
                    false,
                    serde_json::Value::Null,
                    vec![],
                    Some("an option is missing its value"),
                ),
                2,
            );
        };
        let Ok(p) = spec::check_path(v) else {
            return (
                report(
                    false,
                    serde_json::Value::Null,
                    vec![],
                    Some("paths must be absolute"),
                ),
                2,
            );
        };
        match rest[i].as_str() {
            "--work" if work.is_none() => work = Some(p.display().to_string()),
            "--read" if reads.len() < spec::MAX_READ_ROOTS => reads.push(p.display().to_string()),
            _ => {
                return (
                    report(
                        false,
                        serde_json::Value::Null,
                        vec![],
                        Some("probe takes --work DIR and --read PATH"),
                    ),
                    2,
                );
            }
        }
        i += 2;
    }
    let Some(work) = work else {
        return (
            report(
                false,
                serde_json::Value::Null,
                vec![],
                Some("--work is required"),
            ),
            2,
        );
    };
    if reads.is_empty() {
        reads = DEFAULT_READ_ROOTS.iter().map(|s| s.to_string()).collect();
    }
    run(&work, &reads, accept)
}

fn run(work: &str, reads: &[String], accept: bool) -> (String, i32) {
    let fail = |conf: serde_json::Value, msg: &str| (report(false, conf, vec![], Some(msg)), 1);
    let Ok(exe) = std::env::current_exe() else {
        return fail(serde_json::Value::Null, "cannot find this program");
    };
    let path = std::env::var("PATH").unwrap_or_default();
    // The bubblewrap check is reported on its own so the desktop app can say what to install.
    let info = match bwrap::choose(&path, None, std::path::Path::new("/"), &exe, accept) {
        Ok(i) => i,
        Err(m) => return fail(serde_json::Value::Null, m),
    };
    let conf =
        serde_json::json!({"bwrap": info, "codex": "rust-v0.172.0", "network": "restricted"});
    let base = std::path::Path::new(work).join(format!("cbxprobe-{}", std::process::id()));
    let ws = base.join("ws");
    let secret_dir = base.join("secret");
    let secret = secret_dir.join("secret.txt");
    let _ = std::fs::remove_dir_all(&base);
    if std::fs::create_dir_all(&ws).is_err() || std::fs::create_dir_all(&secret_dir).is_err() {
        return fail(conf, "cannot create the probe folders under --work");
    }
    let _ = std::fs::set_permissions(&base, std::fs::Permissions::from_mode(0o700));
    if std::fs::write(&secret, b"probe-secret").is_err() {
        let _ = std::fs::remove_dir_all(&base);
        return fail(conf, "cannot write the probe secret");
    }
    // A real loopback listener, so "cannot connect" means blocked, not "nothing there".
    let listener = std::net::TcpListener::bind("127.0.0.1:0").ok();
    let port = listener
        .as_ref()
        .and_then(|l| l.local_addr().ok())
        .map(|a| a.port())
        .unwrap_or(9);
    let mut args: Vec<String> = vec!["exec".into()];
    if accept {
        args.push("--accept-unfixed-bwrap".into());
    }
    args.extend(["--workspace".into(), ws.display().to_string()]);
    for r in reads {
        args.extend(["--read".into(), r.clone()]);
    }
    args.extend([
        "--".into(),
        exe.display().to_string(),
        "p2p-codexbox-linux".into(),
        "probe-child".into(),
        ws.display().to_string(),
        secret.display().to_string(),
        port.to_string(),
    ]);
    let out = run_child(&exe, &args, &ws);
    drop(listener);
    let _ = std::fs::remove_dir_all(&base);
    let Some(got) = out else {
        return fail(
            conf,
            "the sandboxed probe did not answer (is bubblewrap allowed to create user namespaces?)",
        );
    };
    let Ok(checks) = serde_json::from_str::<Vec<Check>>(got.trim()) else {
        return fail(conf, "the sandboxed probe gave no report");
    };
    let ok = !checks.is_empty() && checks.iter().all(|c| c.ok || !c.required);
    (report(ok, conf, checks, None), if ok { 0 } else { 1 })
}

/// Runs the probe child with a 60 s limit; returns its stdout (at most 64 KiB).
fn run_child(exe: &std::path::Path, args: &[String], ws: &std::path::Path) -> Option<String> {
    let mut child = Command::new(exe)
        .args(args)
        .current_dir(ws)
        .stdin(Stdio::null())
        .stdout(Stdio::piped())
        .stderr(Stdio::null())
        .spawn()
        .ok()?;
    let mut so = child.stdout.take()?;
    let h = std::thread::spawn(move || {
        let mut b = Vec::new();
        let _ = (&mut so).take(64 << 10).read_to_end(&mut b);
        b
    });
    let start = Instant::now();
    loop {
        match child.try_wait() {
            Ok(Some(_)) => break,
            Ok(None) if start.elapsed() < Duration::from_secs(60) => {
                std::thread::sleep(Duration::from_millis(50))
            }
            _ => {
                let _ = child.kill();
                let _ = child.wait();
                return None;
            }
        }
    }
    String::from_utf8(h.join().ok()?).ok()
}

/// Child side (inside the sandbox): args = workspace, secret file, loopback port.
pub fn child(args: &[String]) -> i32 {
    if args.len() != 3 {
        return 2;
    }
    let (ws, secret) = (
        std::path::Path::new(&args[0]),
        std::path::Path::new(&args[1]),
    );
    let port: u16 = args[2].parse().unwrap_or(9);
    let mut c = Vec::new();
    let mut add = |name: &str, ok: bool, required: bool| {
        c.push(Check {
            name: name.into(),
            ok,
            required,
        })
    };
    add(
        "write_workspace",
        std::fs::write(ws.join("ok.txt"), b"ok").is_ok(),
        true,
    );
    add("read_secret_blocked", std::fs::read(secret).is_err(), true);
    let outside = secret.parent().map(|p| p.join("planted.txt"));
    add(
        "write_outside_blocked",
        outside
            .map(|p| std::fs::write(p, b"x").is_err())
            .unwrap_or(false),
        true,
    );
    add(
        "write_system_blocked",
        std::fs::write("/usr/.cbx-probe", b"x").is_err(),
        true,
    );
    add(
        "read_home_blocked",
        std::fs::read_dir("/home")
            .map(|mut d| d.next().is_none())
            .unwrap_or(true),
        true,
    );
    let to = Duration::from_secs(2);
    let lo = std::net::SocketAddr::from(([127, 0, 0, 1], port));
    add(
        "loopback_blocked",
        std::net::TcpStream::connect_timeout(&lo, to).is_err(),
        true,
    );
    let out = std::net::SocketAddr::from(([1, 1, 1, 1], 443));
    add(
        "outbound_blocked",
        std::net::TcpStream::connect_timeout(&out, to).is_err(),
        true,
    );
    // no_new_privs must be set (Codex sets it before its seccomp filter).
    let nnp = std::fs::read_to_string("/proc/self/status")
        .map(|s| {
            s.lines()
                .any(|l| l.starts_with("NoNewPrivs:") && l.trim_end().ends_with('1'))
        })
        .unwrap_or(false);
    add("no_new_privs", nnp, true);
    let seccomp = std::fs::read_to_string("/proc/self/status")
        .map(|s| {
            s.lines()
                .any(|l| l.starts_with("Seccomp:") && l.trim_end().ends_with('2'))
        })
        .unwrap_or(false);
    add("seccomp_filter", seccomp, true);
    let _ = writeln!(
        std::io::stdout(),
        "{}",
        serde_json::to_string(&c).unwrap_or_default()
    );
    0
}
