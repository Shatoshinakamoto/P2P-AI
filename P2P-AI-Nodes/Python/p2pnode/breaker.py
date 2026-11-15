"""Circuit breaker for the provider Ollama connection (the Python node's twin of the Go node's backend_breaker.go).

Purpose: when the backend container dies, its Compose name stops resolving, and on Docker Desktop every lookup of it
then takes about 4 s before it fails (measured on the PC, 2026-11-15). The node makes several backend calls per
heartbeat and per job, so jobs sent right after a backend crash waited 10 to 30 s before the gateway could fail over.
With the breaker the first failed connect marks the backend down; until a background probe reaches it again, every
backend connect fails at once, the heartbeat reports no loaded model (the gateway stops routing here) and
run_inference is refused with ``unavailable`` (the gateway fails over at once).

Security: a bounded, fail-fast reaction to an unreachable backend (NIST SC-5, CWE-400). Only a failed connection
trips it; an HTTP error status from a live backend does not. The probe is a fixed GET /api/version through a client
with the same address policy (CWE-918).
"""
import threading
import time

#: How often an open breaker probes the backend (seconds). Tests shorten it.
PROBE_EVERY_S = 1.0


class BackendDown(ConnectionError):
    """Raised at once for a backend connect while the breaker is open."""

    def __init__(self):
        super().__init__("backend unreachable")


class Breaker:
    """Thread-safe open/closed state with one background prober.

    :param probe: callable that returns normally when the backend answers and raises otherwise; it must not go
        through this breaker.
    """

    def __init__(self, probe):
        self._probe = probe
        self._lock = threading.Lock()
        self._down = False
        self._probing = False

    def is_open(self):
        with self._lock:
            return self._down

    def ok(self):
        with self._lock:
            self._down = False

    def trip(self):
        """Mark the backend unreachable and start the prober unless it runs already."""
        with self._lock:
            self._down = True
            if self._probing:
                return
            self._probing = True
        threading.Thread(target=self._loop, name="backend-probe", daemon=True).start()

    def _loop(self):
        while True:
            time.sleep(PROBE_EVERY_S)
            try:
                self._probe()
            except Exception:  # still unreachable (or answering badly): keep the breaker open
                continue
            with self._lock:
                self._down, self._probing = False, False
            return
