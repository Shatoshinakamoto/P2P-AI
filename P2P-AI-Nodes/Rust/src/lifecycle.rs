//! Node lifecycle rules shared by the run loop, event delivery and shutdown (NODE-SPEC section 11, vectors
//! `backoff`), plus the OS signal hook that starts a graceful shutdown.
//!
//! Purpose: one place for the reconnect backoff, the retry rule for terminal job events and command results, and the
//! shutdown grace period, so the Rust node behaves exactly like the Go, Python, TypeScript and C++ nodes.
//!
//! Inputs / trust boundaries: HTTP status codes from the gateway (untrusted, only compared with fixed ranges), the
//! node's own stop flag, and SIGINT/SIGTERM (Windows: Ctrl+C, Ctrl+Break) from the OS. Outputs: delays, retry
//! decisions and a "signalled" flag.
//!
//! Security controls:
//! - Bounded retries (3 attempts, 0.5 s and 1 s apart) and a bounded backoff (at most 60 s), so a failing gateway
//!   can't make the node spin or wait forever (CWE-400, CWE-835; NIST SP 800-53 SC-5).
//! - Jitter spreads the reconnects of many nodes after a gateway restart (SC-5).
//! - Only network errors, 429 and 5xx are retried; any other 4xx (401, 404, ...) is final (fail closed).
//! - The signal handler only stores to an atomic flag, which is async-signal-safe (CWE-479, CWE-364).
//! - The jitter uses `rand::random` on purpose: the value is not a secret.
//!
//! Dependencies: `rand` (already a dependency). The signal hook calls the C library's `signal()` on Unix and
//! `SetConsoleCtrlHandler` on Windows directly, so no extra crate is needed.
use crate::http::HttpErr;
use serde_json::Value;
use std::sync::atomic::{AtomicBool, Ordering};
use std::time::Duration;

/// Longest reconnect backoff in seconds.
pub const MAX_BACKOFF_S: f64 = 60.0;
/// Attempts for a terminal event or command result (the first try plus two retries).
pub const ATTEMPTS: usize = 3;
/// Waits before the second and the third attempt, in seconds.
pub const RETRY_DELAYS_S: [f64; 2] = [0.5, 1.0];
/// How long shutdown waits for running jobs to end before the process exits.
pub const SHUTDOWN_GRACE_S: f64 = 5.0;

/// Wait before the next reconnect attempt: `backoff_s × (0.5 + r ÷ 2)` for `r` in [0, 1), so between half and all
/// of the backoff ("equal jitter").
pub fn backoff_delay(backoff_s: f64, r: f64) -> f64 {
    backoff_s * (0.5 + r / 2.0)
}

/// Backoff after one more failure: doubled, at most [`MAX_BACKOFF_S`].
pub fn next_backoff(backoff_s: f64) -> f64 {
    (backoff_s * 2.0).min(MAX_BACKOFF_S)
}

/// Whether a failed send may be tried again. `status` is the HTTP status of the answer, or 0 for a network error
/// (no answer). True for 0, 429 and 500-599.
pub fn retryable(status: u16) -> bool {
    status == 0 || status == 429 || (500..=599).contains(&status)
}

/// [`backoff_delay`] with a fresh random `r` (not security relevant, see the module header).
pub fn jittered(backoff_s: f64) -> f64 {
    backoff_delay(backoff_s, rand::random::<f64>())
}

/// The status [`retryable`] expects for an HTTP error: the status, or 0 for a network or other error.
pub fn status_of(e: &HttpErr) -> u16 {
    match e {
        HttpErr::Status(c) => *c,
        HttpErr::Other(_) => 0,
    }
}

/// Whether an event ends a job (only those are retried).
pub fn is_terminal(ev: &Value) -> bool {
    matches!(ev["type"].as_str(), Some("completed") | Some("error"))
}

/// Calls `send` up to [`ATTEMPTS`] times while the failure is retryable and `stopping()` is false; returns the last
/// result. SECURITY: bounded attempts and fixed delays (CWE-400); never holds up shutdown.
pub fn send_with_retry<T>(
    mut send: impl FnMut() -> Result<T, HttpErr>,
    stopping: impl Fn() -> bool,
) -> Result<T, HttpErr> {
    let mut attempt = 0;
    loop {
        let r = send();
        match &r {
            Err(e) if attempt + 1 < ATTEMPTS && !stopping() && retryable(status_of(e)) => {
                std::thread::sleep(Duration::from_secs_f64(RETRY_DELAYS_S[attempt]));
                if stopping() {
                    return r;
                }
                attempt += 1;
            }
            _ => return r,
        }
    }
}

/// Set by the signal handler; the CLI copies it into the node's stop flag.
static SIGNALLED: AtomicBool = AtomicBool::new(false);

/// True once SIGINT/SIGTERM (Windows: Ctrl+C or Ctrl+Break) has arrived.
pub fn signalled() -> bool {
    SIGNALLED.load(Ordering::SeqCst)
}

#[cfg(unix)]
extern "C" fn on_signal(_sig: i32) {
    // SECURITY: only an atomic store, which is async-signal-safe.
    SIGNALLED.store(true, Ordering::SeqCst);
}

/// Installs the shutdown signal handlers (NODE-SPEC 11): SIGINT and SIGTERM.
#[cfg(unix)]
pub fn install_signal_handlers() {
    extern "C" {
        fn signal(signum: i32, handler: usize) -> usize;
    }
    const SIGINT: i32 = 2;
    const SIGTERM: i32 = 15; // the same number on Linux, macOS and the BSDs
                             // SAFETY: on_signal has the C signature signal() expects and only touches an atomic.
    unsafe {
        signal(SIGINT, on_signal as extern "C" fn(i32) as usize);
        signal(SIGTERM, on_signal as extern "C" fn(i32) as usize);
    }
}

#[cfg(windows)]
extern "system" fn on_console_ctrl(ctrl_type: u32) -> i32 {
    // CTRL_C_EVENT = 0, CTRL_BREAK_EVENT = 1. Other events (close, logoff, shutdown) keep the default handling.
    if ctrl_type == 0 || ctrl_type == 1 {
        SIGNALLED.store(true, Ordering::SeqCst);
        return 1;
    }
    0
}

/// Installs the shutdown handler (NODE-SPEC 11): Ctrl+C and Ctrl+Break.
#[cfg(windows)]
pub fn install_signal_handlers() {
    #[link(name = "kernel32")]
    extern "system" {
        fn SetConsoleCtrlHandler(handler: extern "system" fn(u32) -> i32, add: i32) -> i32;
    }
    // SAFETY: on_console_ctrl has the HandlerRoutine signature and only touches an atomic.
    unsafe {
        SetConsoleCtrlHandler(on_console_ctrl, 1);
    }
}
