#!/usr/bin/env python3
"""Load and soak test: many concurrent chat requests against a test gateway, with latency and error stats.

Purpose: production-readiness lists "no load or soak test" as a blocker (docs/production-readiness.md,
NEXT_TODO gate G9, MASTER-TODO section 2). The latency baseline (scripts/latency_baseline.py) sends one
request at a time; this script is the concurrent step after it (latency roadmap stage 1). It:

1. creates ``--keys`` throwaway API keys limited to ``--model`` (so per-key limits can be spread or hit);
2. runs ``--concurrency`` client threads for ``--duration`` seconds (closed loop: each thread sends its
   next request when the last one finished, optionally paced to ``--rate`` requests per second in total);
3. records, per request, the status class, the client-side total time and, for streams, the time to the
   first chunk; groups them per ``--window`` seconds so a soak run shows drift over time;
4. deletes the keys in a ``finally`` block and writes a JSON report (``--out``) and a text summary.
5. (added 2026-11-22) while running, rewrites ``<--out>.partial`` after every ``--window`` and prints one
   line per finished window, so a run cut short by a host crash or power loss still leaves its figures
   up to the last window (two 24 h soaks on the owner's PC lost everything to host crashes);
6. (added 2026-11-22) on Windows, asks the OS not to go to idle sleep while it runs
   (``SetThreadExecutionState``; no privilege needed, released when the process ends), because a load
   or soak run sends no keyboard or mouse input and the default power plan sleeps after 10 minutes.

It can run in two modes, chosen by the gateway's configuration rather than by this script:
- capacity (``deploy/compose.load.yml`` raises the per-key and per-IP limits): measures throughput and
  latency of gateway -> node -> backend under concurrency;
- shedding (the gateway's default limits): checks that overload is answered with 429/503 and never with
  other 5xx answers, timeouts or dropped connections (``--allow-status 429,503``).

Inputs and trust boundaries:
- ``--gateway`` URL: http on a loopback host, or https. The admin key is sent there, so any other
  target is refused (CWE-319, CWE-918).
- Environment: ``GATEWAY_ADMIN_KEY`` (only to create and delete the throwaway keys). Secret: never
  printed, logged or written to the report (CWE-532). The throwaway keys are never written either.
- Gateway answers are untrusted: every body is read with a size cap (CWE-400) and only status codes,
  sizes and times reach the report; no answer text is copied (CWE-200).

Security controls: allow-listed target, bounded concurrency, duration and request count (it cannot be
turned into an unbounded flood tool: hard caps below, NIST SC-5), secrets only from the environment,
keys limited to one model with a token cap and deleted in ``finally`` (NIST AC-2, AC-6).

Exit codes: 0 when the error rate is at or under ``--max-error-rate`` and, when given, p95 is at or
under ``--max-p95-ms`` and the rate of successful requests at or over ``--min-ok-rps``; 1 when a threshold failed; 2 for a bad option, a refused URL, a missing
environment variable or when no key could be created.

The partial report has the same fields as the final one plus ``"partial": true`` and no verdict. It is
written to a temporary file in the same folder and renamed over the old one (``os.replace``), so a crash
mid-write never leaves a torn file. It holds no secrets (same content rules as the final report, CWE-532).

Dependencies: Python standard library only (no new package, CLAUDE.md section 2); ``ctypes`` for the
Windows sleep request.
"""
from __future__ import annotations

import argparse
import http.client
import json
import math
import os
import random
import sys
import tempfile
import threading
import time
import urllib.parse
from concurrent.futures import ThreadPoolExecutor

# SECURITY: hard caps so the tool stays a test harness, not a flood tool (NIST SC-5).
MAX_CONCURRENCY = 512
MAX_DURATION_S = 26 * 3600  # a 24 h soak plus margin
MAX_KEYS = 64
MAX_BODY_BYTES = 1 << 20  # SECURITY: cap on any answer body (CWE-400)
REQUEST_TIMEOUT_S = 120
ERROR_BACKOFF_S = 0.2  # pause after a non-2xx answer or a transport error
# Fixed prompts so runs on different machines or commits compare like with like.
PROMPTS = (
    "Count from 1 to 10, separated by spaces.",
    "Name three primary colors in one short sentence.",
    "Reply with the single word: ready",
)


def percentile(sorted_vals: list[float], q: float) -> float | None:
    """Return the q-quantile (0..1) of an already sorted list by linear interpolation, or None if empty."""
    if not sorted_vals:
        return None
    pos = (len(sorted_vals) - 1) * q
    lo, hi = math.floor(pos), math.ceil(pos)
    if lo == hi:
        return sorted_vals[lo]
    return sorted_vals[lo] + (sorted_vals[hi] - sorted_vals[lo]) * (pos - lo)


def stats(values: list[float]) -> dict:
    """Count, mean, p50, p95, p99 and max of a list of milliseconds (rounded to 0.1 ms)."""
    v = sorted(values)
    out = {"count": len(v)}
    if v:
        out.update({
            "mean_ms": round(sum(v) / len(v), 1),
            "p50_ms": round(percentile(v, 0.50), 1),
            "p95_ms": round(percentile(v, 0.95), 1),
            "p99_ms": round(percentile(v, 0.99), 1),
            "max_ms": round(v[-1], 1),
        })
    return out


class Target:
    """Validated gateway address; opens one HTTP(S) connection per call.

    Security: only https, or http to a loopback host, is accepted, because the admin key and the
    API keys travel to it (CWE-319, CWE-918). https uses the default context: certificate and
    host-name checks stay on (CWE-295).
    """

    def __init__(self, url: str):
        u = urllib.parse.urlsplit(url)
        if u.scheme not in ("http", "https") or not u.hostname:
            raise ValueError("--gateway must be an http(s) URL")
        if u.scheme == "http" and u.hostname not in ("127.0.0.1", "localhost", "::1"):
            # SECURITY: plain http only on loopback; anything else must be https.
            raise ValueError("--gateway: http is allowed only on a loopback host; use https")
        if u.path not in ("", "/") or u.query or u.fragment or u.username or u.password:
            raise ValueError("--gateway must be scheme://host[:port] only")
        self.scheme, self.host = u.scheme, u.hostname
        self.port = u.port or (443 if u.scheme == "https" else 80)

    def conn(self) -> http.client.HTTPConnection:
        cls = http.client.HTTPSConnection if self.scheme == "https" else http.client.HTTPConnection
        return cls(self.host, self.port, timeout=REQUEST_TIMEOUT_S)


def call(t: Target, method: str, path: str, key: str, body=None) -> tuple[int, bytes]:
    """One request with a bounded read. Returns (status, body); status 0 means a transport error."""
    c = t.conn()
    try:
        data = None if body is None else json.dumps(body).encode()
        c.request(method, path, body=data, headers={"Authorization": "Bearer " + key, "Content-Type": "application/json"})
        r = c.getresponse()
        return r.status, r.read(MAX_BODY_BYTES)  # SECURITY: bounded read (CWE-400)
    finally:
        c.close()


class Recorder:
    """Thread-safe store of per-request samples, grouped by time window."""

    def __init__(self, start: float, window_s: int):
        self.start, self.window_s = start, window_s
        self.lock = threading.Lock()
        self.samples: list[tuple[float, int, float, float | None]] = []  # (t, status, total_ms, ttfb_ms)

    def add(self, status: int, total_ms: float, ttfb_ms: float | None) -> None:
        with self.lock:
            self.samples.append((time.monotonic() - self.start, status, total_ms, ttfb_ms))


class Client:
    """One keep-alive HTTP(S) connection per client thread, reopened after any transport error.

    Reusing the connection is what real API clients do, and it keeps a fast run from exhausting the
    load machine's ephemeral ports (a run of short connections leaves each port in TIME_WAIT).
    """

    def __init__(self, t: Target):
        self.t, self.c = t, None

    def close(self) -> None:
        if self.c is not None:
            self.c.close()
            self.c = None

    def chat(self, key: str, model: str, stream: bool, max_tokens: int) -> tuple[int, float, float | None]:
        """Send one chat completion; return (status, total ms, ms to the first body byte for streams).

        Status 0 means a transport error (timeout, refused or dropped connection). The answer text is
        read and discarded, never stored (CWE-200), and at most MAX_BODY_BYTES are read (CWE-400).
        """
        body = {"model": model, "stream": stream, "max_tokens": max_tokens,
                "messages": [{"role": "user", "content": random.choice(PROMPTS)}]}
        t0 = time.monotonic()
        ttfb = None
        try:
            if self.c is None:
                self.c = self.t.conn()
            self.c.request("POST", "/v1/chat/completions", body=json.dumps(body).encode(),
                           headers={"Authorization": "Bearer " + key, "Content-Type": "application/json"})
            r = self.c.getresponse()
            status = r.status
            read = 0
            first = r.read(1)
            if first:
                ttfb = (time.monotonic() - t0) * 1000
                read = 1
            while read < MAX_BODY_BYTES:
                chunk = r.read(min(65536, MAX_BODY_BYTES - read))
                if not chunk:
                    break
                read += len(chunk)
            if read >= MAX_BODY_BYTES or r.will_close:
                self.close()  # SECURITY: an oversized answer is not drained further; start a fresh connection
        except (OSError, http.client.HTTPException):
            status = 0
            self.close()
        return status, (time.monotonic() - t0) * 1000, (ttfb if stream else None)


def keep_awake() -> None:
    """Ask Windows not to enter idle sleep while this process runs; a no-op on other systems.

    Uses ``SetThreadExecutionState(ES_CONTINUOUS | ES_SYSTEM_REQUIRED)``: no privilege is needed, the
    display may still turn off, and the request ends with the process (so a crashed run cannot leave the
    machine awake for good). Failures are ignored: sleeping is a lost run, not a security problem.

    Security: calls one documented kernel32 function with constant flags; no input reaches it.
    """
    if os.name != "nt":
        return
    try:
        import ctypes
        es_continuous, es_system_required = 0x80000000, 0x00000001
        ctypes.windll.kernel32.SetThreadExecutionState(es_continuous | es_system_required)
    except (AttributeError, OSError):
        pass


def build_report(a: argparse.Namespace, t: Target, allowed: set[int], samples: list, elapsed: float) -> dict:
    """Return the report dict (no verdict) for ``samples`` collected over ``elapsed`` seconds.

    Used for the final report and for the partial one written after every window. Only counts, status
    codes and times go in: no key, prompt or answer text (CWE-532, CWE-200).
    """
    by_status: dict[str, int] = {}
    for _, s, _, _ in samples:
        by_status[str(s)] = by_status.get(str(s), 0) + 1
    ok = [x for x in samples if 200 <= x[1] < 300]
    expected = [x for x in samples if x[1] in allowed]
    errors = [x for x in samples if not (200 <= x[1] < 300) and x[1] not in allowed]
    total = len(samples)
    error_rate = (len(errors) / total) if total else 1.0
    windows = []
    nwin = max(1, math.ceil(elapsed / a.window))
    for w in range(nwin):
        ws = [x for x in samples if w * a.window <= x[0] < (w + 1) * a.window]
        wok = [x[2] for x in ws if 200 <= x[1] < 300]
        werr = sum(1 for x in ws if not (200 <= x[1] < 300) and x[1] not in allowed)
        windows.append({"window": w, "start_s": w * a.window, "requests": len(ws), "errors": werr,
                        "rps": round(len(ws) / a.window, 2), "latency_ok": stats(wok)})
    return {
        "config": {"concurrency": a.concurrency, "duration_s": a.duration, "rate": a.rate, "keys": a.keys,
                   "stream": a.stream, "max_tokens": a.max_tokens, "model": a.model, "allow_status": sorted(allowed),
                   "max_error_rate": a.max_error_rate, "max_p95_ms": a.max_p95_ms, "min_ok_rps": a.min_ok_rps,
                   "require_recovery": a.require_recovery,
                   "gateway": f"{t.scheme}://{t.host}:{t.port}"},
        "elapsed_s": round(elapsed, 1),
        "requests": total, "ok": len(ok), "expected_refusals": len(expected), "errors": len(errors),
        "error_rate": round(error_rate, 5), "throughput_rps": round(total / elapsed, 2) if elapsed else 0,
        "ok_rps": round(len(ok) / elapsed, 2) if elapsed else 0,
        "by_status": by_status,
        "latency_ok_total": stats([x[2] for x in ok]),
        "latency_ok_first_chunk": stats([x[3] for x in ok if x[3] is not None]),
        "windows": windows,
    }


def write_json_atomic(path: str, data: dict) -> None:
    """Write ``data`` as JSON to ``path`` through a temp file in the same folder and ``os.replace``.

    A crash or power loss mid-write leaves either the old file or the new one, never a torn one.
    Security: the temp file is made by ``tempfile.mkstemp`` (private, unpredictable name, CWE-377).
    """
    folder = os.path.dirname(os.path.abspath(path))
    fd, tmp = tempfile.mkstemp(prefix=".load-report-", suffix=".tmp", dir=folder)
    try:
        with os.fdopen(fd, "w", encoding="utf-8") as f:
            json.dump(data, f, indent=2)
            f.flush()
            os.fsync(f.fileno())
        os.replace(tmp, path)
    except BaseException:
        try:
            os.unlink(tmp)
        except OSError:
            pass
        raise


def main() -> int:
    ap = argparse.ArgumentParser(description="Concurrent load / soak test against a test gateway.")
    ap.add_argument("--gateway", default="http://127.0.0.1:8080")
    ap.add_argument("--model", required=True)
    ap.add_argument("--concurrency", type=int, default=8)
    ap.add_argument("--duration", type=int, default=60, help="seconds")
    ap.add_argument("--rate", type=float, default=0.0, help="total requests per second (0 = as fast as answers come)")
    ap.add_argument("--keys", type=int, default=1, help="throwaway API keys; threads use them round robin")
    ap.add_argument("--stream", choices=("off", "on", "mixed"), default="mixed")
    ap.add_argument("--max-tokens", type=int, default=32)
    ap.add_argument("--window", type=int, default=60, help="seconds per report window")
    ap.add_argument("--allow-status", default="", help="comma-separated status codes counted as expected, not errors (e.g. 429,503)")
    ap.add_argument("--max-error-rate", type=float, default=0.01, help="highest share of error answers that still passes")
    ap.add_argument("--max-p95-ms", type=float, default=0.0, help="highest p95 of successful requests that passes (0 = no check)")
    ap.add_argument("--min-ok-rps", type=float, default=0.0, help="lowest rate of successful requests that passes (0 = no check)")
    ap.add_argument("--require-recovery", action="store_true",
                    help="fail unless the last full window has successful requests and no errors (chaos runs)")
    ap.add_argument("--out", default="", help="write the JSON report here")
    a = ap.parse_args()

    # SECURITY: allow-list validation of every option (CWE-20).
    if not (1 <= a.concurrency <= MAX_CONCURRENCY and 1 <= a.duration <= MAX_DURATION_S and 1 <= a.keys <= MAX_KEYS
            and 1 <= a.max_tokens <= 4096 and 1 <= a.window <= 3600 and 0 <= a.rate <= 10000
            and 0 <= a.max_error_rate <= 1 and a.max_p95_ms >= 0 and a.min_ok_rps >= 0):
        print("an option is out of range", file=sys.stderr)
        return 2
    if not a.model or len(a.model) > 128 or not all(ch.isalnum() or ch in "._:-/" for ch in a.model):
        print("--model: letters, digits and ._:-/ only", file=sys.stderr)
        return 2
    try:
        allowed = {int(x) for x in a.allow_status.split(",") if x.strip()}
        t = Target(a.gateway)
    except ValueError as e:
        print(str(e), file=sys.stderr)
        return 2
    admin = os.environ.get("GATEWAY_ADMIN_KEY", "")
    if len(admin) < 16:
        print("GATEWAY_ADMIN_KEY is not set", file=sys.stderr)
        return 2

    keys: list[tuple[str, str]] = []  # (id, secret); secrets stay in memory only (CWE-532)
    try:
        for i in range(a.keys):
            s, raw = call(t, "POST", "/v1/admin/keys", admin,
                          {"name": f"load-test-{i}", "models": [a.model], "monthly_token_cap": 50_000_000})
            try:
                k = json.loads(raw)
            except ValueError:
                k = {}
            secret = k.get("key") or k.get("secret") or k.get("api_key") or ""
            kid = k.get("id") or k.get("key_id") or ""
            if s not in (200, 201) or not secret or not kid:
                print(f"could not create throwaway key {i} (status {s})", file=sys.stderr)
                return 2
            keys.append((kid, secret))

        start = time.monotonic()
        rec = Recorder(start, a.window)
        stop_at = start + a.duration
        pace = (a.concurrency / a.rate) if a.rate > 0 else 0.0  # seconds between one thread's requests

        def worker(n: int) -> None:
            key = keys[n % len(keys)][1]
            cl = Client(t)
            i = 0
            try:
                while time.monotonic() < stop_at:
                    stream = a.stream == "on" or (a.stream == "mixed" and (n + i) % 2 == 0)
                    t0 = time.monotonic()
                    status, total, ttfb = cl.chat(key, a.model, stream, a.max_tokens)
                    rec.add(status, total, ttfb)
                    i += 1
                    if not 200 <= status < 300:
                        # A refused or failed request is retried after a pause, as a polite client would;
                        # without it a failing gateway turns the run into a tight loop (NIST SC-5).
                        time.sleep(ERROR_BACKOFF_S)
                    elif pace:
                        time.sleep(max(0.0, pace - (time.monotonic() - t0)))
            finally:
                cl.close()

        done = threading.Event()

        def progress() -> None:
            # One line per finished window on stdout (load.log) and, with --out, a partial report, so a host
            # crash keeps the figures up to the last window instead of losing the whole run.
            w = 0
            while not done.wait(max(0.0, start + (w + 1) * a.window - time.monotonic())):
                with rec.lock:
                    snap = list(rec.samples)
                ws = [x for x in snap if w * a.window <= x[0] < (w + 1) * a.window]
                wok = sorted(x[2] for x in ws if 200 <= x[1] < 300)
                werr = sum(1 for x in ws if not (200 <= x[1] < 300) and x[1] not in allowed)
                print(f"window {w} +{w * a.window}s: {len(ws)} req, {werr} err, p95 {None if not wok else round(percentile(wok, 0.95), 1)} ms",
                      flush=True)
                if a.out:
                    rep = build_report(a, t, allowed, snap, time.monotonic() - start)
                    rep["partial"] = True
                    try:
                        write_json_atomic(a.out + ".partial", rep)
                    except OSError as e:
                        print(f"warning: could not write the partial report ({e.__class__.__name__})", file=sys.stderr)
                w += 1

        print(f"load: {a.concurrency} clients, {a.keys} keys, {a.duration}s, stream={a.stream}, model={a.model}", flush=True)
        keep_awake()
        mon = threading.Thread(target=progress, name="progress", daemon=True)
        mon.start()
        try:
            with ThreadPoolExecutor(max_workers=a.concurrency) as pool:
                for n in range(a.concurrency):
                    pool.submit(worker, n)
        finally:
            done.set()
            mon.join(timeout=10)
        elapsed = time.monotonic() - start
    finally:
        for kid, _ in keys:
            try:
                call(t, "DELETE", "/v1/admin/keys/" + urllib.parse.quote(kid, safe=""), admin)
            except (OSError, http.client.HTTPException):
                print(f"warning: could not delete throwaway key {kid}", file=sys.stderr)

    samples = rec.samples
    report = build_report(a, t, allowed, samples, elapsed)
    ok = [x for x in samples if 200 <= x[1] < 300]
    expected = [x for x in samples if x[1] in allowed]
    errors = [x for x in samples if not (200 <= x[1] < 300) and x[1] not in allowed]
    total, error_rate, by_status, windows = len(samples), report["error_rate"], report["by_status"], report["windows"]
    if not total:
        error_rate = 1.0
    failed = []
    if error_rate > a.max_error_rate:
        failed.append(f"error rate {error_rate:.4f} > {a.max_error_rate}")
    p95 = report["latency_ok_total"].get("p95_ms")
    if a.max_p95_ms and (p95 is None or p95 > a.max_p95_ms):
        failed.append(f"p95 {p95} ms > {a.max_p95_ms} ms")
    if a.min_ok_rps and report["ok_rps"] < a.min_ok_rps:
        failed.append(f"successful requests {report['ok_rps']}/s < {a.min_ok_rps}/s")
    if not ok and not allowed:
        failed.append("no successful request")
    if a.require_recovery:
        # The last full window (the one ending at --duration; the short tail after it holds only requests that
        # were in flight) must have successes and no errors: after a fault the service must be back, not just
        # inside the error budget (a run that sheds everything after a gateway restart passed the budget alone).
        full = [w for w in windows if (w["start_s"] + a.window) <= a.duration]
        last = full[-1] if full else (windows[-1] if windows else None)
        ok_last = 0 if last is None else last["latency_ok"]["count"]
        if last is None or ok_last == 0 or last["errors"]:
            failed.append("no recovery: the last full window had %d successful requests and %d errors"
                          % (ok_last, 0 if last is None else last["errors"]))
    report["verdict"] = "fail" if failed else "pass"
    report["failed_checks"] = failed

    lt = report["latency_ok_total"]
    print(f"requests {total}  ok {len(ok)}  expected refusals {len(expected)}  errors {len(errors)}  "
          f"error rate {error_rate:.4f}  {report['throughput_rps']} req/s")
    print(f"latency ok: p50 {lt.get('p50_ms')} ms  p95 {lt.get('p95_ms')} ms  p99 {lt.get('p99_ms')} ms  max {lt.get('max_ms')} ms")
    print("by status: " + ", ".join(f"{k}={v}" for k, v in sorted(by_status.items())))
    for w in windows:
        print(f"  window {w['window']:>3} +{w['start_s']:>6}s  {w['requests']:>6} req  {w['errors']:>4} err  "
              f"p95 {w['latency_ok'].get('p95_ms')} ms")
    print("VERDICT " + report["verdict"] + ("" if not failed else ": " + "; ".join(failed)))
    if a.out:
        write_json_atomic(a.out, report)
        try:
            os.unlink(a.out + ".partial")  # the final report supersedes it
        except OSError:
            pass
    return 1 if failed else 0


if __name__ == "__main__":
    sys.exit(main())
