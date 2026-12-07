//! memguard.rs -- bounds how much memory the Codex library's output capture may use in this
//! helper process (closes the `TODO(security)` that run_windows.rs carried until 2026-12-07).
//!
//! Problem: the Codex Windows sandbox library (tag rust-v0.172.0) reads the command's stdout
//! and stderr into growing in-memory buffers and returns them only when the command ends. We cut
//! each stream to `max_output_bytes` afterwards, but until then a job that prints gigabytes made
//! this helper hold gigabytes until the wall-time limit ended it (CWE-400, CWE-770). The library
//! offers no output cap, only a cancellation predicate that it polls every 50 ms while it waits
//! for the command (`WindowsSandboxCancellationToken`).
//!
//! How it works: before the run we read this process's private bytes (the baseline). The
//! cancellation predicate reads them again on every poll; when the growth passes a budget
//! derived from `max_output_bytes` the guard trips, the predicate answers "cancel", and the
//! library ends the command's whole job (process tree). run_windows.rs then reports the run as
//! finished with `output_limited: true`, exit code [`EXIT_OUTPUT_LIMIT`] and both streams marked
//! truncated, so the caller can tell it apart from a timeout or a normal exit.
//!
//! Budget: each stream may legitimately hold up to `max_output_bytes`, and a growing `Vec` may
//! hold up to twice its length while it reallocates, so the two streams together may use up to
//! 4 x `max_output_bytes`; the elevated path also decodes base64 frames. [`HEADROOM`] (128 MiB)
//! covers that, the library's own allocations and allocator slack, so a job that stays inside
//! its output cap is never stopped by the guard. With the largest cap the contract allows
//! (64 MiB) the guard trips at 384 MiB of growth. Between two polls (50 ms) a very fast writer
//! can add some more; the bound is "budget plus 50 ms of pipe throughput", not exact.
//!
//! Security controls: CWE-400 / CWE-770 (bounded memory per job, fail closed by ending the job,
//! not by aborting the helper); NIST SC-6 (resource availability); no input from the request
//! is used except the already-checked `max_output_bytes` (1 B..64 MiB, contract.rs). When the
//! memory counter cannot be read the guard does not trip (the job objects of the callers still
//! bound the helper, docs section 6); that is logged once to stderr.
//!
//! Dependencies: on Windows, windows-sys (`Win32_System_ProcessStatus`, `Win32_System_Threading`)
//! already in Cargo.toml; the budget logic is plain Rust and tested on every platform.

#![cfg_attr(not(windows), allow(dead_code))]

use std::sync::Arc;
use std::sync::atomic::{AtomicBool, Ordering};

/// Extra memory, beyond 4 x the output cap, that a run may use before the guard trips.
pub const HEADROOM: u64 = 128 << 20;

/// Exit code reported when the guard ended the command (like 124 for a timeout).
pub const EXIT_OUTPUT_LIMIT: i32 = 125;

/// The growth in private bytes allowed for one run with this per-stream output cap.
///
/// # Arguments
/// * `max_output_bytes` - the checked per-stream cap (contract.rs allows 1 B to 64 MiB).
///
/// # Returns
/// `4 * max_output_bytes + HEADROOM`, saturating (never wraps, CWE-190).
pub fn budget(max_output_bytes: usize) -> u64 {
    (max_output_bytes as u64)
        .saturating_mul(4)
        .saturating_add(HEADROOM)
}

/// Whether a reading of `now` private bytes is past `budget` of growth over `baseline`.
///
/// A reading below the baseline (memory was freed) counts as no growth.
pub fn over(baseline: u64, now: u64, budget: u64) -> bool {
    now.saturating_sub(baseline) > budget
}

/// One run's guard: the baseline, the budget, a sampler and the tripped flag.
///
/// The sampler returns this process's current private bytes, or `None` when it cannot be read.
pub struct Guard<S: Fn() -> Option<u64> + Send + Sync + 'static> {
    baseline: Option<u64>,
    budget: u64,
    sample: S,
    tripped: Arc<AtomicBool>,
    warned: AtomicBool,
}

impl<S: Fn() -> Option<u64> + Send + Sync + 'static> Guard<S> {
    /// Creates a guard and takes the baseline reading now.
    pub fn new(max_output_bytes: usize, sample: S) -> Self {
        let baseline = sample();
        Guard {
            baseline,
            budget: budget(max_output_bytes),
            sample,
            tripped: Arc::new(AtomicBool::new(false)),
            warned: AtomicBool::new(false),
        }
    }

    /// The cancellation predicate: true once memory growth passed the budget (and from then on).
    ///
    /// SECURITY: once tripped it stays tripped, so the library keeps cancelling even if memory
    /// drops while it tears the job down (no flapping).
    pub fn should_cancel(&self) -> bool {
        if self.tripped.load(Ordering::SeqCst) {
            return true;
        }
        match (self.baseline, (self.sample)()) {
            (Some(base), Some(now)) if over(base, now, self.budget) => {
                self.tripped.store(true, Ordering::SeqCst);
                true
            }
            (Some(_), Some(_)) => false,
            _ => {
                // The counter is unreadable: do not cancel (availability), but say so once.
                if !self.warned.swap(true, Ordering::SeqCst) {
                    eprintln!(
                        "p2p-winbox-codex: memory guard off: the memory counter cannot be read"
                    );
                }
                false
            }
        }
    }

    /// Whether the guard ended the run.
    pub fn tripped(&self) -> bool {
        self.tripped.load(Ordering::SeqCst)
    }
}

/// This process's private bytes (commit charge), from `K32GetProcessMemoryInfo`.
#[cfg(windows)]
pub fn private_bytes() -> Option<u64> {
    use windows_sys::Win32::System::ProcessStatus::{
        K32GetProcessMemoryInfo, PROCESS_MEMORY_COUNTERS, PROCESS_MEMORY_COUNTERS_EX,
    };
    use windows_sys::Win32::System::Threading::GetCurrentProcess;
    let mut c: PROCESS_MEMORY_COUNTERS_EX = unsafe { std::mem::zeroed() };
    let size = std::mem::size_of::<PROCESS_MEMORY_COUNTERS_EX>() as u32;
    c.cb = size;
    // SAFETY: `c` is a properly sized, writable PROCESS_MEMORY_COUNTERS_EX and `cb` says so; the
    // pseudo handle from GetCurrentProcess needs no closing.
    let ok = unsafe {
        K32GetProcessMemoryInfo(
            GetCurrentProcess(),
            (&mut c as *mut PROCESS_MEMORY_COUNTERS_EX).cast::<PROCESS_MEMORY_COUNTERS>(),
            size,
        )
    };
    (ok != 0).then_some(c.PrivateUsage as u64)
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::sync::atomic::AtomicU64;

    #[test]
    fn budget_covers_four_caps_plus_headroom_and_saturates() {
        assert_eq!(budget(1 << 20), (4 << 20) + HEADROOM);
        assert_eq!(budget(64 << 20), (256 << 20) + HEADROOM);
        assert_eq!(budget(usize::MAX), u64::MAX);
    }

    #[test]
    fn over_counts_growth_only() {
        assert!(!over(100, 50, 10)); // memory freed: no growth
        assert!(!over(100, 110, 10)); // exactly the budget is allowed
        assert!(over(100, 111, 10));
    }

    #[test]
    fn guard_trips_once_past_budget_and_stays_tripped() {
        let mem = Arc::new(AtomicU64::new(1_000));
        let m = Arc::clone(&mem);
        let g = Guard::new(1, move || Some(m.load(Ordering::SeqCst)));
        assert!(!g.should_cancel());
        // Growth within 4 x cap + headroom: keep running.
        mem.store(1_000 + budget(1), Ordering::SeqCst);
        assert!(!g.should_cancel());
        assert!(!g.tripped());
        // One byte more: cancel.
        mem.store(1_001 + budget(1), Ordering::SeqCst);
        assert!(g.should_cancel());
        assert!(g.tripped());
        // Memory drops while the job is torn down: still cancelled.
        mem.store(1_000, Ordering::SeqCst);
        assert!(g.should_cancel());
    }

    #[test]
    fn unreadable_counter_never_cancels() {
        let g = Guard::new(1, || None);
        assert!(!g.should_cancel());
        assert!(!g.should_cancel());
        assert!(!g.tripped());
        // Baseline readable, later readings not: still no cancel.
        let first = Arc::new(AtomicBool::new(true));
        let f = Arc::clone(&first);
        let g = Guard::new(1, move || {
            if f.swap(false, Ordering::SeqCst) {
                Some(1)
            } else {
                None
            }
        });
        assert!(!g.should_cancel());
    }
}
