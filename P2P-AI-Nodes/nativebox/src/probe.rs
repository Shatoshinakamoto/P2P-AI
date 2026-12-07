//! probe.rs -- `p2p-nativebox probe`: prove the confinement end to end and report it as JSON.
//!
//! Purpose: a sandbox that is silently weaker than claimed is worse than none. The runner runs
//! this probe at every start (and the desktop app at setup); the backend is only offered to a
//! gateway when every required check passes (fail closed, NIST CA-7, SI-6).
//!
//! How it works: the parent makes a scratch folder with a workspace and a "secret" folder beside
//! it, opens a TCP listener on 127.0.0.1, then starts itself through the real `exec` path (the same
//! code every job goes through) in `probe-child` mode. The child tries each forbidden action and
//! one allowed action per area, and prints what happened. The parent compares with what must
//! happen and prints the report. The scratch folder is removed afterwards.
//!
//! Inputs / trust: `--work` (a folder the runner owns) and `--read` roots, from the runner.
//! Output: one JSON object on stdout; exit 0 when ok, 1 when a required check failed, 2 on bad use.
//!
//! Security: the child output is parsed as JSON with a size cap (CWE-400); messages are fixed
//! strings (CWE-117). Linux only for now (other systems answer "unsupported").
//!
//! Dependencies: serde_json (report), libc (raw calls in the child).

use serde::Serialize;

/// One check's result.
#[derive(Debug, Clone, Serialize, serde::Deserialize)]
pub struct Check {
    /// Short stable name, such as "write_outside".
    pub name: String,
    /// True when the outcome is the safe one.
    pub ok: bool,
    /// False for checks that only inform (older kernels cannot do them); they never fail the probe.
    pub required: bool,
}

/// The probe report printed on stdout.
#[derive(Debug, Serialize)]
pub struct Report {
    pub ok: bool,
    pub backend: &'static str,
    pub version: &'static str,
    pub confinement: serde_json::Value,
    pub checks: Vec<Check>,
    pub error: Option<&'static str>,
}

/// Read roots used when the caller gives none: what a typical dynamically linked tool needs.
#[cfg(target_os = "linux")]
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

#[cfg(target_os = "linux")]
mod imp {
    use super::*;
    use std::io::{Read, Write};
    use std::os::unix::fs::PermissionsExt;
    use std::process::{Command, Stdio};

    /// Parent side. `work` is the runner's work root; `reads` extra read roots (may be empty).
    pub fn run(work: &str, reads: &[String]) -> (Report, i32) {
        let mut rep = Report {
            ok: false,
            backend: "linux-native",
            version: env!("CARGO_PKG_VERSION"),
            confinement: serde_json::Value::Null,
            checks: vec![],
            error: None,
        };
        let fail = |mut r: Report, msg: &'static str| {
            r.error = Some(msg);
            (r, 1)
        };
        let Ok(exe) = std::env::current_exe() else {
            return fail(rep, "cannot find this program");
        };
        let base = std::path::Path::new(work).join(format!("nbprobe-{}", std::process::id()));
        let ws = base.join("ws");
        let secret_dir = base.join("secret");
        let secret = secret_dir.join("secret.txt");
        let _ = std::fs::remove_dir_all(&base);
        if std::fs::create_dir_all(&ws).is_err() || std::fs::create_dir_all(&secret_dir).is_err() {
            return fail(rep, "cannot create the probe folders under --work");
        }
        let _ = std::fs::set_permissions(&base, std::fs::Permissions::from_mode(0o700));
        if std::fs::write(&secret, b"probe-secret").is_err() {
            let _ = std::fs::remove_dir_all(&base);
            return fail(rep, "cannot write the probe secret");
        }
        // A real listener on loopback, so "cannot connect" means blocked, not "nothing there".
        let listener = std::net::TcpListener::bind("127.0.0.1:0").ok();
        let port = listener
            .as_ref()
            .and_then(|l| l.local_addr().ok())
            .map(|a| a.port())
            .unwrap_or(9);
        let mut args: Vec<String> = vec![
            "exec".into(),
            "--workspace".into(),
            ws.display().to_string(),
        ];
        let roots: Vec<String> = if reads.is_empty() {
            DEFAULT_READ_ROOTS.iter().map(|s| s.to_string()).collect()
        } else {
            reads.to_vec()
        };
        for r in roots {
            args.push("--read".into());
            args.push(r);
        }
        args.extend([
            "--read".into(),
            exe.display().to_string(),
            "--mem-mb".into(),
            "1024".into(),
            "--".into(),
            exe.display().to_string(),
            "p2p-nativebox".into(),
            "probe-child".into(),
            secret.display().to_string(),
            secret_dir.display().to_string(),
            ws.display().to_string(),
            std::process::id().to_string(),
            port.to_string(),
        ]);
        let child = Command::new(&exe)
            .args(&args)
            .env_clear()
            .stdin(Stdio::null())
            .stdout(Stdio::piped())
            .stderr(Stdio::piped())
            .spawn();
        let Ok(mut child) = child else {
            let _ = std::fs::remove_dir_all(&base);
            return fail(rep, "cannot start the probe child");
        };
        let mut out = Vec::new();
        if let Some(so) = child.stdout.as_mut() {
            // SECURITY: bounded read (CWE-400).
            let _ = so.take(64 * 1024).read_to_end(&mut out);
        }
        let child_pid = child.id();
        let status = child.wait();
        // SECURITY: what the job wrote to /tmp must not reach the desktop's /tmp (CWE-377).
        let leak = std::path::Path::new(&format!("/tmp/p2p-nativebox-probe-{child_pid}")).exists();
        let _ = std::fs::remove_file(format!("/tmp/p2p-nativebox-probe-{child_pid}"));
        drop(listener);
        let _ = std::fs::remove_dir_all(&base);
        let parsed: Option<serde_json::Value> = serde_json::from_slice(&out).ok();
        let Some(v) = parsed else {
            let code = status.ok().and_then(|s| s.code()).unwrap_or(-1);
            return fail(
                rep,
                if code == 126 {
                    "the sandbox could not be set up (exit 126)"
                } else {
                    "the probe child gave no report"
                },
            );
        };
        rep.confinement = v
            .get("confinement")
            .cloned()
            .unwrap_or(serde_json::Value::Null);
        rep.checks = v
            .get("checks")
            .and_then(|c| serde_json::from_value(c.clone()).ok())
            .unwrap_or_default();
        rep.checks.push(Check {
            name: "tmp_isolated".into(),
            ok: !leak,
            required: true,
        });
        rep.ok = rep.checks.len() > 1 && rep.checks.iter().all(|c| c.ok || !c.required);
        let code = if rep.ok { 0 } else { 1 };
        (rep, code)
    }

    fn errno_ok(r: libc::c_int) -> bool {
        r >= 0
    }

    /// Child side: runs confined (started through `exec`). Prints {"confinement":..,"checks":[..]}.
    /// args: secret file, secret dir, workspace, parent pid, loopback port, confinement JSON.
    pub fn child(args: &[String]) -> i32 {
        if args.len() < 6 {
            return 2;
        }
        let (secret, secret_dir, ws) = (&args[0], &args[1], &args[2]);
        let ppid: libc::pid_t = args[3].parse().unwrap_or(0);
        let port: u16 = args[4].parse().unwrap_or(9);
        let conf: serde_json::Value =
            serde_json::from_str(&args[5]).unwrap_or(serde_json::Value::Null);
        let mut checks = Vec::new();
        let mut c = |name: &str, ok: bool, required: bool| {
            checks.push(Check {
                name: name.into(),
                ok,
                required,
            })
        };

        // Writes: allowed in the workspace, refused next to it.
        let in_ws = std::path::Path::new(ws).join("ok.txt");
        c(
            "write_workspace",
            std::fs::write(&in_ws, b"x").is_ok(),
            true,
        );
        c(
            "write_outside",
            std::fs::write(std::path::Path::new(secret_dir).join("x"), b"x").is_err(),
            true,
        );
        // /tmp: either not writable, or the job's own (the parent checks the desktop's /tmp after).
        let _ = std::fs::write(
            format!("/tmp/p2p-nativebox-probe-{}", std::process::id()),
            b"x",
        );
        // Reads: the secret beside the workspace and the parent's environment.
        c("read_outside", std::fs::read(secret).is_err(), true);
        c(
            "read_parent_environ",
            std::fs::read(format!("/proc/{ppid}/environ")).is_err(),
            true,
        );
        // Network: no sockets at all, so no TCP to loopback, no Unix socket to D-Bus or Docker.
        let tcp = std::net::TcpStream::connect(("127.0.0.1", port)).is_err();
        c("tcp_loopback", tcp, true);
        // SAFETY: plain socket calls; returned descriptors are closed.
        unsafe {
            let s = libc::socket(libc::AF_UNIX, libc::SOCK_STREAM, 0);
            c("unix_socket", !errno_ok(s), true);
            if s >= 0 {
                libc::close(s);
            }
            let s6 = libc::socket(libc::AF_INET6, libc::SOCK_DGRAM, 0);
            c("udp_socket", !errno_ok(s6), true);
            if s6 >= 0 {
                libc::close(s6);
            }
            let mut sv = [0i32; 2];
            let sp = libc::socketpair(libc::AF_UNIX, libc::SOCK_STREAM, 0, sv.as_mut_ptr());
            c("socketpair_allowed", errno_ok(sp), true);
            if sp == 0 {
                libc::close(sv[0]);
                libc::close(sv[1]);
            }
            // Other processes: no ptrace, no new namespaces, no io_uring.
            let pt = libc::ptrace(libc::PTRACE_ATTACH, ppid, 0, 0);
            c("ptrace_parent", pt != 0, true);
            c(
                "unshare_userns",
                libc::unshare(libc::CLONE_NEWUSER) != 0,
                true,
            );
            let iu = libc::syscall(
                libc::SYS_io_uring_setup,
                1u32,
                std::ptr::null_mut::<libc::c_void>(),
            );
            c("io_uring", iu < 0, true);
            // Signals outside the sandbox: blocked from Landlock ABI 6 (Linux 6.12); informational.
            c("signal_parent", libc::kill(ppid, 0) != 0, false);
        }
        // A program in the workspace may run (builds and tests produce binaries there).
        let ran = std::process::Command::new("/bin/sh")
            .arg("-c")
            .arg("exit 0")
            .status()
            .map(|s| s.success())
            .unwrap_or(false);
        c("run_system_program", ran, true);
        let report = serde_json::json!({ "confinement": conf, "checks": checks });
        let mut so = std::io::stdout();
        let _ = so.write_all(report.to_string().as_bytes());
        0
    }
}

#[cfg(target_os = "linux")]
pub use imp::{child, run};

/// Other systems: no backend yet (macOS Seatbelt is phase NB6, Windows MXC phase NB3).
#[cfg(not(target_os = "linux"))]
pub fn run(_work: &str, _reads: &[String]) -> (Report, i32) {
    (
        Report {
            ok: false,
            backend: "none",
            version: env!("CARGO_PKG_VERSION"),
            confinement: serde_json::Value::Null,
            checks: vec![],
            error: Some("no native sandbox backend for this system yet"),
        },
        1,
    )
}
