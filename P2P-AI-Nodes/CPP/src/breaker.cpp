// breaker.cpp -- circuit breaker for the provider Ollama connection (the C++ node's twin of the Go node's
// backend_breaker.go and the Python node's breaker.py).
//
// Purpose: when the backend container dies, its Compose name stops resolving, and on Docker Desktop every lookup of
// it then takes about 4 s before it fails (measured on the PC, 2026-11-15). The node makes several backend calls per
// heartbeat and per job, so jobs sent right after a backend crash waited 10 to 30 s before the gateway could fail
// over. With the breaker the first request that gets no answer at all marks the backend down; until a background
// probe reaches it again, every backend request fails at once (HttpErr(0, BACKEND_DOWN)), the heartbeat reports no
// loaded model (the gateway stops routing here) and run_inference is refused with `unavailable` (the gateway fails
// over at once).
//
// Inputs: only the outcome of the node's own backend requests (no answer vs. an answer). Output: open/closed state.
// SECURITY: a bounded, fail-fast reaction to an unreachable backend (NIST SC-5, CWE-400). Only a request with no
// response trips it; an HTTP error status from a live backend does not, and neither does a request the node stopped
// itself. The probe is a fixed GET /api/version through a client with the same address policy (CWE-918). One prober
// thread at most per breaker (CWE-770); it holds only a weak reference, so a destroyed client ends it.
// Dependencies: the C++ standard library only.
#include <system_error>
#include "p2p.hpp"

namespace p2p {
std::atomic<int> g_breaker_probe_ms{1000};

bool BackendBreaker::is_open() const {
  std::lock_guard<std::mutex> g(mu_);
  return down_;
}

void BackendBreaker::ok() {
  std::lock_guard<std::mutex> g(mu_);
  down_ = false;
}

void BackendBreaker::trip() {
  {
    std::lock_guard<std::mutex> g(mu_);
    down_ = true;
    if (probing_) return;
    probing_ = true;
  }
  std::weak_ptr<BackendBreaker> w = weak_from_this();
  try {
    std::thread([w] {
      for (;;) {
        std::this_thread::sleep_for(std::chrono::milliseconds(g_breaker_probe_ms.load()));
        auto b = w.lock();
        if (!b) return;  // the Ollama client is gone
        bool up = false;
        try { up = b->probe_(); } catch (...) { up = false; }  // still unreachable: keep the breaker open
        if (up) {
          std::lock_guard<std::mutex> g(b->mu_);
          b->down_ = false;
          b->probing_ = false;
          return;
        }
      }
    }).detach();
  } catch (const std::system_error&) {
    // No thread to close it again: fail open to the plain behaviour (every request tries the backend) rather than
    // refusing all work for good.
    std::lock_guard<std::mutex> g(mu_);
    down_ = false;
    probing_ = false;
  }
}
}  // namespace p2p
