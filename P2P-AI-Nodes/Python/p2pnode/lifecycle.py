"""Node lifecycle rules shared by the run loop, event delivery and shutdown (NODE-SPEC section 11, vectors ``backoff``).

Purpose: one place for the reconnect backoff, the retry rule for terminal job events and command results, and the
shutdown grace period, so the Python node behaves exactly like the Go, Rust, TypeScript and C++ nodes.

Inputs / trust boundaries: HTTP status codes from the gateway (untrusted, only compared with fixed ranges) and the
node's own stop flag. Outputs: delays in seconds and yes/no retry decisions.

Security controls:
- Bounded retries (3 attempts, 0.5 s and 1 s apart) and a bounded backoff (at most 60 s) so a failing gateway can't make
  the node spin or wait forever (CWE-400, CWE-835; NIST SP 800-53 SC-5).
- Jitter spreads the reconnects of many nodes after a gateway restart, so they don't hit it all at once (SC-5).
- Only network errors, 429 and 5xx are retried; a 4xx answer (401, 404, ...) is final, so the node never repeats a
  request the gateway refused (fail closed).
- The jitter uses Python's ordinary ``random`` module on purpose: the value is not a secret and needs no CSPRNG.

Dependencies: standard library only (``random``, ``time``).
"""
import random
import time

#: Longest reconnect backoff in seconds.
MAX_BACKOFF_S = 60.0
#: Attempts for a terminal event or command result (the first try plus two retries).
ATTEMPTS = 3
#: Waits before the second and the third attempt, in seconds.
RETRY_DELAYS_S = (0.5, 1.0)
#: How long shutdown waits for running jobs to end before the process exits.
SHUTDOWN_GRACE_S = 5.0
#: Event types that end a job; only these are retried.
TERMINAL_EVENTS = ("completed", "error")


def backoff_delay(backoff_s, r):
    """Return the wait before the next reconnect attempt.

    :param backoff_s: the current backoff in seconds (1 to 60).
    :param r: a number in [0, 1), normally ``random.random()``.
    :returns: ``backoff_s * (0.5 + r / 2)``, so between half and all of the backoff ("equal jitter").
    """
    return backoff_s * (0.5 + r / 2)


def next_backoff(backoff_s):
    """Return the backoff after one more failure: doubled, at most ``MAX_BACKOFF_S``."""
    return min(MAX_BACKOFF_S, backoff_s * 2)


def retryable(status):
    """Return True when a failed send may be tried again.

    :param status: the HTTP status of the answer, or 0 for a network error (no answer at all).
    :returns: True for 0, 429 and 500-599; False for everything else (2xx, 3xx and every other 4xx).
    """
    return status == 0 or status == 429 or 500 <= status <= 599


def send_with_retry(send, status_of, stopping):
    """Call ``send()`` up to ``ATTEMPTS`` times while the failure is retryable and the node is not stopping.

    :param send: function that performs one attempt and raises on failure.
    :param status_of: function mapping the raised exception to an HTTP status (0 = network error).
    :param stopping: function returning True once shutdown has begun (then no further attempt is made).
    :returns: ``send()``'s result.
    :raises: the last exception when every attempt failed or the failure is not retryable.

    Security: bounded attempts and fixed delays (CWE-400); ``stopping`` is checked before every retry so shutdown is
    never held up by a gateway that is down.
    """
    for attempt in range(ATTEMPTS):
        try:
            return send()
        except Exception as e:  # the caller decides what to log; we only decide whether to try again
            if attempt + 1 >= ATTEMPTS or stopping() or not retryable(status_of(e)):
                raise
            time.sleep(RETRY_DELAYS_S[attempt])
            if stopping():
                raise


def jittered(backoff_s):
    """``backoff_delay`` with a fresh random ``r`` (not security relevant, see the module header)."""
    return backoff_delay(backoff_s, random.random())  # nosec B311 - jitter is not a secret
