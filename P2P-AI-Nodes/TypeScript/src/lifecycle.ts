// Node lifecycle rules shared by the run loop, event delivery and shutdown (NODE-SPEC section 11, vectors `backoff`).
//
// Purpose: one place for the reconnect backoff, the retry rule for terminal job events and command results, and the
// shutdown grace period, so the TypeScript node behaves exactly like the Go, Rust, Python and C++ nodes.
//
// Inputs / trust boundaries: HTTP status codes from the gateway (untrusted, only compared with fixed ranges) and the
// node's own stop flag. Outputs: delays in seconds and yes/no retry decisions.
//
// Security controls:
// - Bounded retries (3 attempts, 0.5 s and 1 s apart) and a bounded backoff (at most 60 s), so a failing gateway can't
//   make the node spin or wait forever (CWE-400, CWE-835; NIST SP 800-53 SC-5).
// - Jitter spreads the reconnects of many nodes after a gateway restart (SC-5).
// - Only network errors, 429 and 5xx are retried; any other 4xx (401, 404, ...) is final (fail closed).
// - The jitter uses Math.random() on purpose: the value is not a secret and needs no CSPRNG.
//
// Dependencies: none (language built-ins only).

/** Longest reconnect backoff in seconds. */
export const MAX_BACKOFF_S = 60;
/** Attempts for a terminal event or command result (the first try plus two retries). */
export const ATTEMPTS = 3;
/** Waits before the second and the third attempt, in seconds. */
export const RETRY_DELAYS_S = [0.5, 1.0];
/** How long shutdown waits for running jobs to end before the process exits. */
export const SHUTDOWN_GRACE_S = 5.0;
/** Event types that end a job; only these are retried. */
export const TERMINAL_EVENTS = new Set(["completed", "error"]);

/**
 * Wait before the next reconnect attempt ("equal jitter").
 * @param backoffS the current backoff in seconds (1 to 60).
 * @param r a number in [0, 1), normally Math.random().
 * @returns backoffS × (0.5 + r ÷ 2): between half and all of the backoff.
 */
export function backoffDelay(backoffS: number, r: number): number { return backoffS * (0.5 + r / 2); }

/** Backoff after one more failure: doubled, at most MAX_BACKOFF_S. */
export function nextBackoff(backoffS: number): number { return Math.min(MAX_BACKOFF_S, backoffS * 2); }

/**
 * Whether a failed send may be tried again.
 * @param status HTTP status of the answer, or 0 for a network error (no answer at all).
 * @returns true for 0, 429 and 500-599; false for everything else.
 */
export function retryable(status: number): boolean { return status === 0 || status === 429 || (status >= 500 && status <= 599); }

/** backoffDelay with a fresh random r (not security relevant, see the file header). */
export function jittered(backoffS: number): number { return backoffDelay(backoffS, Math.random()); }

/** Sleep hook, replaceable in tests. */
export const timing = { sleep: (s: number) => new Promise<void>((r) => setTimeout(r, s * 1000)) };

/**
 * Run send() up to ATTEMPTS times while the failure is retryable and the node is not stopping.
 * @param send one attempt; rejects on failure.
 * @param statusOf maps the rejection to an HTTP status (0 = network error).
 * @param stopping true once shutdown has begun; then no further attempt is made.
 * @returns send()'s result; rejects with the last error when every attempt failed or the failure is final.
 * SECURITY: bounded attempts and fixed delays (CWE-400); never holds up shutdown.
 */
export async function sendWithRetry<T>(send: () => Promise<T>, statusOf: (e: unknown) => number, stopping: () => boolean): Promise<T> {
  for (let attempt = 0; ; attempt++) {
    try { return await send(); }
    catch (e) {
      if (attempt + 1 >= ATTEMPTS || stopping() || !retryable(statusOf(e))) throw e;
      await timing.sleep(RETRY_DELAYS_S[attempt]);
      if (stopping()) throw e;
    }
  }
}
