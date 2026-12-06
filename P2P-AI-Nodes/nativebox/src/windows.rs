//! windows.rs -- the Windows backend `windows-mxc`: run one command inside a Microsoft MXC
//! ProcessContainer (ADR-057, docs/features/native-sandbox.md).
//!
//! Purpose: on Windows 11 desktops without Docker, Podman or a VM, give a job step the same
//! promises the sandbox VM gives it: writes only to its workspace, no reads of the user's files,
//! no network (host loopback included), no access to the desktop. No administrator setup, no
//! extra user account: ProcessContainer is a native Windows process security environment.
//!
//! How it works: `p2p-nativebox run` reads ONE request on stdin (contract.rs, the same version-1
//! contract as p2p-winbox-codex, so the Go runner reuses one code path), checks it, builds an MXC
//! `ContainerRequest` (filesystem roots, deny-all network, UI isolation, timeout), spawns it with
//! piped stdio, reads at most `max_output_bytes` of each stream (the rest is drained and dropped)
//! and writes ONE JSON result on stdout. `p2p-nativebox check` asks MXC whether native
//! ProcessContainer can serve such a request on this computer.
//!
//! Trust boundaries: the request comes from the local Go runner, but program, arguments, folder
//! and environment come from a gateway job (untrusted); contract.rs checks every field first.
//!
//! Security controls:
//!   - NIST AC-3/AC-6, CWE-284: read-write only the writable roots, read-only the read roots and
//!     the program's folder, deny_read on top; everything else is denied by ProcessContainer.
//!   - NIST SC-7, CWE-918: egress default Deny, ingress default Deny, host loopback Deny.
//!   - UI isolation: no clipboard, no input injection, no handles to outside windows, no global
//!     atoms, no desktop switching, logoff or settings changes (MXC job-object UI limits). Win32k
//!     system calls stay allowed: with them off PowerShell, git, node and whoami fail to start
//!     (STATUS_DLL_INIT_FAILED, PC test 2026-12-06); accepted risk in docs/SECURITY-LOG.md.
//!   - CWE-78/CWE-88: only `.exe` programs (contract.rs); arguments are quoted with the MSVC
//!     CommandLineToArgvW rules, so each argument reaches the program exactly as sent.
//!   - CWE-400/CWE-770: wall-clock timeout enforced by MXC (whole process tree), bounded output.
//!   - Privacy (NIST AC-21, CISA Secure by Design): built with MXC_TELEMETRY_COMPONENT_PATH set
//!     empty (.cargo/config.toml), so MXC's events are never routed to Microsoft's telemetry.
//!   - CWE-209: fixed error codes and messages; MXC's own error text goes to stderr only.
//!
//! Dependencies: mxc-sdk (Microsoft, MIT, crates.io, pinned in Cargo.toml).

use crate::cmdline::command_line;
use crate::contract::{self, Backend, Checked, Response};
use mxc_sdk::v1::{
    self, ClipboardPolicy, ContainerRequest, FilesystemPolicy, NetworkAction, NetworkEgressPolicy,
    NetworkIngressPolicy, NetworkPolicy, SpawnOptions, UiPolicy, WaitResult,
};
use std::io::{Read, Write};

/// The program's own folder (it must be readable for the program to load).
fn program_dir(program: &str) -> Option<String> {
    let i = program.rfind('\\')?;
    let d = &program[..i];
    // A drive root ("C:") is never granted as a read root.
    (d.len() > 2).then(|| d.to_string())
}

/// Builds the MXC request for a checked contract request.
///
/// Security: deny-by-default network in both directions (host loopback included), filesystem
/// limited to the given roots, every MXC UI limit on except the Win32k system-call block.
pub fn container_request(c: &Checked) -> ContainerRequest {
    let mut readonly = c.read_roots.clone();
    if let Some(d) = program_dir(&c.program) {
        if !readonly.iter().any(|r| contract::is_within(&d, r)) {
            readonly.push(d);
        }
    }
    let mut r = ContainerRequest::new(command_line(&c.program, &c.args));
    r.filesystem = Some(FilesystemPolicy {
        readwrite_paths: c.writable_roots.clone(),
        readonly_paths: readonly,
        denied_paths: c.deny_read.clone(),
        // SECURITY: the grants are removed again when the command ends (no lasting ACL changes).
        clear_policy_on_exit: Some(true),
    });
    // SECURITY: no network at all (NIST SC-7): outbound, inbound and the host's loopback.
    r.network = Some(NetworkPolicy {
        egress: Some(NetworkEgressPolicy {
            default: Some(NetworkAction::Deny),
            allow: None,
            deny: None,
        }),
        ingress: Some(NetworkIngressPolicy {
            default: Some(NetworkAction::Deny),
            host_loopback: Some(NetworkAction::Deny),
        }),
        runtime_config: None,
    });
    // SECURITY: every job-object UI limit stays on (no clipboard, no input injection, no outside
    // window handles or global atoms, no desktop switching, logoff or system settings; MXC's
    // base-process UI defaults). Only `disable` (DisallowWin32kSystemCalls) is off, because most
    // developer tools link user32 and fail to start without Win32k (STATUS_DLL_INIT_FAILED).
    // SECURITY-WARNING: the Win32k system-call surface stays reachable and the job can show a
    // window on the user's desktop; accepted risk (docs/SECURITY-LOG.md 2026-12-06, ADR-057).
    r.ui = Some(UiPolicy {
        disable: false,
        clipboard: ClipboardPolicy::None,
        allow_input_injection: false,
    });
    r.working_directory = Some(c.cwd.clone());
    // SECURITY: the command gets exactly the checked environment plus the fixed system variables;
    // nothing of the helper's own environment (tokens, the user's profile paths) leaks in.
    let mut env: Vec<(String, String)> = contract::system_env(|k| std::env::var(k).ok());
    // A request entry with a system name (any case) is dropped: the checked system value wins, as
    // in p2p-winbox-codex, and Windows never sees the same name twice (CWE-454).
    let user: Vec<(String, String)> = c
        .env
        .iter()
        .filter(|(k, _)| !env.iter().any(|(s, _)| s.eq_ignore_ascii_case(k)))
        .map(|(k, v)| (k.clone(), v.clone()))
        .collect();
    env.extend(user);
    // Windows process containers need LOCALAPPDATA to exist (MXC refuses the launch otherwise), and
    // most tools want TEMP/TMP. When the request sets none, they point at the first writable root
    // (the job's workspace), never at the user's real profile folders (CWE-552, NIST AC-6).
    let ws = c.writable_roots[0].clone();
    for name in ["LOCALAPPDATA", "TEMP", "TMP"] {
        if !env.iter().any(|(k, _)| k.eq_ignore_ascii_case(name)) {
            env.push((name.to_string(), ws.clone()));
        }
    }
    r.environment = Some(env);
    r.inherit_default_environment = Some(false);
    // wall_s is at most 86400 (contract.rs), so the product fits in u32.
    r.timeout_ms = Some((c.wall_s * 1000) as u32);
    r
}

/// Reads at most `cap` bytes from `r`, then keeps draining (and dropping) the rest so the child
/// never blocks on a full pipe. Returns the kept bytes and whether anything was dropped.
fn bounded_read(mut r: Box<dyn Read + Send>, cap: usize) -> (Vec<u8>, bool) {
    let mut kept = Vec::new();
    let mut buf = [0u8; 8192];
    let mut cut = false;
    loop {
        match r.read(&mut buf) {
            Ok(0) | Err(_) => break,
            Ok(n) => {
                let room = cap.saturating_sub(kept.len());
                kept.extend_from_slice(&buf[..n.min(room)]);
                cut |= n > room;
            }
        }
    }
    (kept, cut)
}

/// Runs a checked request and returns the result object.
fn run_checked(c: &Checked) -> Response {
    let req = container_request(c);
    let mut proc = match v1::spawn(req, SpawnOptions::default()) {
        Ok(p) => p,
        Err(e) => {
            // MXC's text may name paths; it goes to the runner's log (stderr), not into the result.
            let _ = writeln!(std::io::stderr(), "p2p-nativebox: mxc spawn failed: {e:?}");
            return Response::failure("spawn_failed", "the sandbox could not start the program");
        }
    };
    let cap = c.max_output_bytes;
    let out = proc
        .take_stdout()
        .map(|s| std::thread::spawn(move || bounded_read(s, cap)));
    let err = proc
        .take_stderr()
        .map(|s| std::thread::spawn(move || bounded_read(s, cap)));
    let waited = proc.wait_detailed();
    let (stdout, out_cut) = out.and_then(|h| h.join().ok()).unwrap_or_default();
    let (stderr, err_cut) = err.and_then(|h| h.join().ok()).unwrap_or_default();
    let (code, timed_out) = match waited {
        Ok(WaitResult::Exited(code)) => (code, false),
        Ok(WaitResult::TimedOut) => (124, true),
        Err(e) => {
            let _ = writeln!(std::io::stderr(), "p2p-nativebox: mxc wait failed: {e:?}");
            return Response::failure(
                "wait_failed",
                "the sandboxed program could not be waited for",
            );
        }
    };
    let mut resp = Response::finished(Backend::WindowsMxc, code, timed_out, &stdout, &stderr, cap);
    // Streams were already cut while reading; report that too.
    resp.stdout_truncated = Some(out_cut || resp.stdout_truncated == Some(true));
    resp.stderr_truncated = Some(err_cut || resp.stderr_truncated == Some(true));
    resp
}

/// `p2p-nativebox run`: one request on stdin, one result on stdout. Exit 0 when the command ran
/// (whatever its own exit code), 1 when the request was refused or the sandbox failed.
pub fn cmd_run() -> i32 {
    let mut raw = Vec::new();
    // SECURITY: bounded read of the request (CWE-400); one byte over the cap is enough to refuse.
    let _ = std::io::stdin()
        .take(contract::MAX_REQUEST_BYTES as u64 + 1)
        .read_to_end(&mut raw);
    let resp = match contract::parse(&raw).and_then(contract::check) {
        Ok(c) => run_checked(&c),
        Err(r) => Response::failure(r.code, r.message),
    };
    let ok = resp.ok;
    let _ = writeln!(
        std::io::stdout(),
        "{}",
        serde_json::to_string(&resp).unwrap_or_default()
    );
    if ok { 0 } else { 1 }
}

/// What `check` prints (the same keys p2p-winbox-codex --check uses, so the runner reads both).
#[derive(serde::Serialize)]
struct CheckReport {
    version: u32,
    setup_complete: bool,
    backends: Vec<&'static str>,
    tier: Option<&'static str>,
    error: Option<String>,
}

/// `p2p-nativebox check`: is native ProcessContainer able to serve a typical job request here?
/// Exit 0 when yes. Needs no administrator rights and changes nothing.
pub fn cmd_check() -> i32 {
    // A typical request shape: deny paths and host-loopback deny are what the job needs.
    let sample = Checked {
        backend: Backend::WindowsMxc,
        program: r"C:\Windows\System32\whoami.exe".into(),
        args: vec![],
        cwd: r"C:\Windows\Temp".into(),
        env: Default::default(),
        writable_roots: vec![r"C:\Windows\Temp".into()],
        read_roots: vec![],
        deny_read: vec![r"C:\Users".into()],
        wall_s: 10,
        max_output_bytes: 1024,
    };
    let report = match v1::probe(Some(&container_request(&sample))) {
        // SECURITY: only the native tier counts (fail closed, NIST SI-6); MXC reports no tier when
        // it cannot serve the request.
        Ok(p) => CheckReport {
            version: contract::CONTRACT_VERSION,
            setup_complete: p.tier.is_some() && p.error.is_none(),
            backends: if p.tier.is_some() && p.error.is_none() {
                vec!["windows-mxc"]
            } else {
                vec![]
            },
            tier: p.tier,
            error: p.error.map(|_| "processcontainer_unavailable".to_string()),
        },
        Err(e) => {
            let _ = writeln!(std::io::stderr(), "p2p-nativebox: mxc probe failed: {e:?}");
            CheckReport {
                version: contract::CONTRACT_VERSION,
                setup_complete: false,
                backends: vec![],
                tier: None,
                error: Some("probe_failed".into()),
            }
        }
    };
    let ok = report.setup_complete;
    let _ = writeln!(
        std::io::stdout(),
        "{}",
        serde_json::to_string(&report).unwrap_or_default()
    );
    if ok { 0 } else { 1 }
}
