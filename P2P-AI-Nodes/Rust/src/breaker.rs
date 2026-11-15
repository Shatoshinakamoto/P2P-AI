//! Circuit breaker for the provider Ollama connection (the Rust node's twin of the Go node's backend_breaker.go and
//! the Python node's breaker.py).
//!
//! Purpose: when the backend container dies, its Compose name stops resolving, and on Docker Desktop every lookup of
//! it then takes about 4 s before it fails (measured on the PC, 2026-11-15). The node makes several backend calls per
//! heartbeat and per job, so jobs sent right after a backend crash waited 10 to 30 s before the gateway could fail
//! over. With the breaker the first request that gets no answer at all marks the backend down; until a background
//! probe reaches it again, every backend request fails at once with [`DOWN`], the heartbeat reports no loaded model
//! (the gateway stops routing here) and run_inference is refused with `unavailable` (the gateway fails over at once).
//!
//! Inputs: only the outcome of the node's own backend requests (no answer vs. an answer). Output: open/closed state.
//! Security: a bounded, fail-fast reaction to an unreachable backend (NIST SC-5, CWE-400). Only a transport error (no
//! response) trips it; an HTTP error status from a live backend does not. The probe is a fixed GET /api/version
//! through a client with the same address policy (CWE-918). One prober thread at most per breaker (CWE-770), and it
//! ends on its own once the backend answers or the breaker is dropped.
//! Dependencies: std only.
use std::sync::atomic::{AtomicU64, Ordering};
use std::sync::{Arc, Mutex, MutexGuard};
use std::time::Duration;

/// How often an open breaker probes the backend, in milliseconds. Tests shorten it.
pub static PROBE_EVERY_MS: AtomicU64 = AtomicU64::new(1000);

/// The error text of a backend request refused at once because the breaker is open.
pub const DOWN: &str = "backend unreachable";

#[derive(Default)]
struct State {
    down: bool,
    probing: bool,
}

/// Open/closed state shared by the provider-Ollama clients, with one background prober.
pub struct Breaker {
    st: Mutex<State>,
    /// One request that bypasses the breaker; true when the backend answered.
    probe: Box<dyn Fn() -> bool + Send + Sync>,
}

impl Breaker {
    /// A closed breaker whose prober calls `probe` (which must not go through this breaker).
    pub fn new(probe: impl Fn() -> bool + Send + Sync + 'static) -> Arc<Self> {
        Arc::new(Breaker {
            st: Mutex::new(State::default()),
            probe: Box::new(probe),
        })
    }

    /// The state, also after a panic in another thread held the lock (the state is two booleans, always valid).
    fn lock(&self) -> MutexGuard<'_, State> {
        self.st.lock().unwrap_or_else(|e| e.into_inner())
    }

    /// True while backend requests must fail at once.
    pub fn is_open(&self) -> bool {
        self.lock().down
    }

    /// A request got an answer (any status): the backend is reachable.
    pub fn ok(&self) {
        self.lock().down = false;
    }

    /// A request got no answer: mark the backend unreachable and start the prober unless it runs already.
    pub fn trip(self: &Arc<Self>) {
        {
            let mut s = self.lock();
            s.down = true;
            if s.probing {
                return;
            }
            s.probing = true;
        }
        // A weak handle: a dropped node (or test client) ends the prober at its next wake instead of keeping it alive.
        let w = Arc::downgrade(self);
        let spawned = std::thread::Builder::new()
            .name("backend-probe".into())
            .spawn(move || loop {
                std::thread::sleep(Duration::from_millis(
                    PROBE_EVERY_MS.load(Ordering::Relaxed),
                ));
                let Some(b) = w.upgrade() else { return };
                if (b.probe)() {
                    let mut s = b.lock();
                    s.down = false;
                    s.probing = false;
                    return;
                }
            });
        if spawned.is_err() {
            // No thread to close it again: fail open to the plain behaviour (every request tries the backend) rather
            // than refusing all work for good.
            let mut s = self.lock();
            s.down = false;
            s.probing = false;
        }
    }
}
