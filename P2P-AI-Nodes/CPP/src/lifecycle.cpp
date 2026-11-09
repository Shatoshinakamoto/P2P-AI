// Node lifecycle rules shared by the run loop, event delivery and shutdown (NODE-SPEC section 11, vectors `backoff`).
//
// Purpose: one place for the reconnect backoff, the retry rule for terminal job events and command results, and the
// shutdown grace period, so the C++ node behaves exactly like the Go, Python, TypeScript and Rust nodes.
//
// Inputs / trust boundaries: HTTP status codes from the gateway (untrusted, only compared with fixed ranges, carried
// in HttpErr) and the node's own stop flag. Outputs: delays in seconds and retry decisions.
//
// Security controls:
// - Bounded retries (3 attempts, 0.5 s and 1 s apart) and a bounded backoff (at most 60 s), so a failing gateway
//   can't make the node spin or wait forever (CWE-400, CWE-835; NIST SP 800-53 SC-5).
// - Jitter spreads the reconnects of many nodes after a gateway restart (SC-5).
// - Only network errors, 429 and 5xx are retried; any other 4xx (401, 404, ...) is final (fail closed).
// - The jitter uses std::mt19937 on purpose: the value is not a secret and needs no CSPRNG. Secrets (nonces, keys)
//   still come from random_bytes() in crypto.cpp.
//
// Dependencies: the C++17 standard library only.
#include <algorithm>
#include <chrono>
#include <exception>
#include <random>
#include <thread>
#include "p2p.hpp"

namespace p2p {

double backoff_delay(double backoff_s, double r) { return backoff_s * (0.5 + r / 2.0); }

double next_backoff(double backoff_s) { return std::min(MAX_BACKOFF_S, backoff_s * 2.0); }

bool retryable(int status) { return status == 0 || status == 429 || (status >= 500 && status <= 599); }

double jittered(double backoff_s) {
  // One generator per thread, so no lock is needed. SECURITY: not a secret (see the file header); never use this
  // generator for keys, nonces or tokens.
  thread_local std::mt19937 gen{std::random_device{}()};
  std::uniform_real_distribution<double> dist(0.0, 1.0);  // [0, 1)
  return backoff_delay(backoff_s, dist(gen));
}

bool is_terminal(const json& ev) {
  if (!ev.is_object() || !ev.contains("type") || !ev["type"].is_string()) return false;
  const std::string& t = ev["type"].get_ref<const std::string&>();
  return t == "completed" || t == "error";
}

void send_with_retry(const std::function<void()>& send, const std::function<bool()>& stopping) {
  for (int attempt = 0;; attempt++) {
    std::exception_ptr last;
    try {
      send();
      return;
    } catch (const HttpErr& e) {
      // e.status is 0 for a transport error, else the gateway's HTTP status.
      // SECURITY: bounded attempts; a 4xx (other than 429) is final; never retry once shutdown began (CWE-400).
      if (attempt + 1 >= RETRY_ATTEMPTS || stopping() || !retryable(e.status)) throw;
      last = std::current_exception();
    } catch (...) {
      // Any other failure counts as a network error (status 0), the same rule as the other four nodes.
      if (attempt + 1 >= RETRY_ATTEMPTS || stopping()) throw;
      last = std::current_exception();
    }
    std::this_thread::sleep_for(std::chrono::duration<double>(RETRY_DELAYS_S[attempt]));
    // The node may have begun shutting down during the wait: give up with the last error rather than hold shutdown up.
    if (stopping()) std::rethrow_exception(last);
  }
}
}  // namespace p2p
