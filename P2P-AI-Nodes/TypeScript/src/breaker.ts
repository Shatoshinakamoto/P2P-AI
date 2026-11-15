// breaker.ts -- circuit breaker for the provider Ollama connection (the TypeScript node's twin of the Go node's
// backend_breaker.go and the Python node's breaker.py).
//
// Purpose: when the backend container dies, its Compose name stops resolving, and on Docker Desktop every lookup of
// it then takes about 4 s before it fails (measured on the PC, 2026-11-15). The node makes several backend calls per
// heartbeat and per job, so jobs sent right after a backend crash waited 10 to 30 s before the gateway could fail
// over. With the breaker the first request that gets no answer at all marks the backend down; until a background
// probe reaches it again, every backend request fails at once with BackendDown, the heartbeat reports no loaded model
// (the gateway stops routing here) and run_inference is refused with `unavailable` (the gateway fails over at once).
//
// Inputs: only the outcome of the node's own backend requests (no answer vs. an answer). Output: open/closed state.
// Security: a bounded, fail-fast reaction to an unreachable backend (NIST SC-5, CWE-400). Only a request that got no
// response trips it; an HTTP error status from a live backend does not, and neither does a request the node stopped
// itself. The probe is a fixed GET /api/version through a client with the same address policy (CWE-918).
// Dependencies: none (Node.js timers only).

/** Raised at once for a backend request while the breaker is open. */
export class BackendDown extends Error {
  constructor() { super("backend unreachable"); this.name = "BackendDown"; }
}

/**
 * Open/closed state with one background prober. JavaScript runs one callback at a time, so no lock is needed.
 * @param probe resolves when the backend answers and rejects otherwise; it must not go through this breaker.
 */
export class Breaker {
  /** How often an open breaker probes the backend (ms). Tests shorten it. */
  static probeEveryMs = 1000;
  private down = false;
  private probing = false;
  // Requests still resolving the backend name or connecting (see `connecting`), each with the function that fails it.
  private connecting = new Set<(e: Error) => void>();
  constructor(private probe: () => Promise<unknown>) {}

  /** True while backend requests must fail at once. */
  isOpen(): boolean { return this.down; }

  /** A request got an answer (any status): the backend is reachable. */
  ok(): void { this.down = false; }

  /**
   * Register a request that is resolving the backend name or connecting; `fail` ends it with an error. Returns the
   * function that unregisters it, which the caller runs once the socket connected or the request ended.
   * Why: Node.js resolves names on a pool of 4 threads, and a lookup of a dead container's name holds a thread for
   * about 4 s, so more than four requests that started before the breaker opened would queue behind each other's
   * lookups. trip() fails them at once instead (CWE-400). A request that has connected reached the backend and is
   * left alone, so a false trip cannot cut a live generation short. (This did not change the 7.3 s worst request of
   * the TypeScript chaos run of 2026-11-15, whose cause is still open: docs/commands/load-test.md.)
   */
  watch(fail: (e: Error) => void): () => void {
    this.connecting.add(fail);
    return () => { this.connecting.delete(fail); };
  }

  /**
   * A request got no answer: mark the backend unreachable, fail every request still resolving or connecting, and
   * start the prober unless it runs already.
   */
  trip(): void {
    this.down = true;
    const waiting = [...this.connecting];
    this.connecting.clear();
    for (const fail of waiting) fail(new BackendDown());
    if (this.probing) return;
    this.probing = true;
    this.schedule();
  }

  /** Probe once after probeEveryMs; close on success, else try again. */
  private schedule(): void {
    const t = setTimeout(() => {
      this.probe().then(() => { this.down = false; this.probing = false; }, () => this.schedule());
    }, Breaker.probeEveryMs);
    // The prober alone must not keep the process alive (a stopped node exits even while its backend is down).
    t.unref?.();
  }
}
