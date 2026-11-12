#!/usr/bin/env python3
"""volunteer_compare.py -- measure one node layout through its gateway's HTTPS API, for the layout comparison.

Purpose: the all-in-one volunteer design asks for test runs that compare today's setup with the new one "for
communication efficiency and task completion as a peer node" (docs/features/volunteer-all-in-one.md, comparison
runs). scripts/volunteer_compare.sh starts each layout (A: deploy/peer-node + deploy/gateway, B: the all-in-one
node attached to that separate gateway, C: the all-in-one stack with its own gateway) and calls this script
against it, so every layout is measured by the same code:
  1. attach: seconds until the gateway lists an attached node (and, with --approve, approves it);
  2. ready: seconds until /v1/models lists the model;
  3. sequential chats: --seq requests one after another, at most one every --seq-interval-ms (latency per
     request, after three warm-ups);
  4. concurrent chats: --concurrency client threads for --duration seconds (successful requests per second,
     latency, error statuses with the gateway's error code, so safety limits and faults are told apart);
  5. code jobs: --runs sandbox jobs through /v1/runs (latency), when the layout has a sandbox.
It writes one JSON report (--out) and prints a one-line summary. Documentation: docs/commands/volunteer-compare.md.

Inputs and trust boundaries:
  --gateway     https URL of the gateway API (no path). The admin key is sent there, so https is required and
                the certificate is verified against --ca (CWE-319, CWE-295, CWE-918).
  --ca          the CA certificate of the gateway under test (public).
  --admin-key-file  the gateway's admin key (secret: read into memory only, never printed, logged or written to
                the report, CWE-532).
Gateway answers are untrusted: bodies are read with a 1 MiB cap (CWE-400), and only statuses, counts and times
reach the report; no answer text is copied (CWE-200).
Security controls: bounded concurrency (at most 64 threads), duration (at most 600 s) and request counts (NIST
SC-5), so it stays a test harness; the throwaway user key is limited to one model with a token cap and deleted in
a finally block (NIST AC-2, AC-6); one key per client thread, at most 64.
Exit codes: 0 measured (the report says what failed, if anything), 1 the layout never became ready, 2 bad option
or missing file.
Dependencies: Python 3 standard library only.
"""
import argparse
import http.client
import json
import os
import ssl
import sys
import threading
import time
import urllib.parse

MAX_BODY = 1 << 20  # SECURITY: cap on any answer body (CWE-400)
MAX_THREADS = 64  # SECURITY: harness, not a flood tool (NIST SC-5)
MAX_DURATION_S = 600
PROMPT = [{"role": "user", "content": "Reply with: ready"}]  # fixed, so layouts compare like with like


class Api:
    """HTTPS client for one gateway, verified against the CA of the layout under test."""

    def __init__(self, url, ca):
        u = urllib.parse.urlsplit(url)
        if u.scheme != "https" or not u.hostname or u.path not in ("", "/") or u.query or u.username:
            raise ValueError("--gateway must be https://host[:port]")
        self.host, self.port = u.hostname, u.port or 443
        self.ctx = ssl.create_default_context(cafile=ca)  # SECURITY: verification on, strict defaults (CWE-295)

    def call(self, method, path, key, body=None, timeout=120):
        """One request. Returns (status, parsed JSON or {}); status 0 means no answer."""
        c = http.client.HTTPSConnection(self.host, self.port, timeout=timeout, context=self.ctx)
        try:
            data = None if body is None else json.dumps(body).encode()
            h = {"Authorization": "Bearer " + key}
            if data is not None:
                h["Content-Type"] = "application/json"
            c.request(method, path, body=data, headers=h)
            r = c.getresponse()
            raw = r.read(MAX_BODY)
            try:
                doc = json.loads(raw or b"{}")
            except ValueError:
                doc = {}
            return r.status, doc if isinstance(doc, dict) else {}
        except (OSError, http.client.HTTPException):
            return 0, {}
        finally:
            c.close()


def pct(values, q):
    """Nearest-rank percentile of a list of numbers (None for an empty list)."""
    if not values:
        return None
    v = sorted(values)
    return round(v[min(len(v) - 1, max(0, int(round(q * len(v) + 0.5)) - 1))], 1)


def stats(ms):
    return {"n": len(ms), "p50_ms": pct(ms, 0.50), "p95_ms": pct(ms, 0.95),
            "mean_ms": round(sum(ms) / len(ms), 1) if ms else None}


def error_code(body):
    """The gateway's error code from an error answer ({"error": {"code": ...}}), or "" when there is none.

    SECURITY: the answer is untrusted; only a short lower-case code made of letters and underscores is kept, never
    the message, so nothing the gateway or node wrote reaches the report as free text (CWE-117, CWE-532).
    """
    err = body.get("error") if isinstance(body.get("error"), dict) else {}
    code = err.get("code")
    if isinstance(code, str) and 0 < len(code) <= 40 and all(c in "abcdefghijklmnopqrstuvwxyz_" for c in code):
        return code
    return ""


def label(status, ok, code=""):
    """Error label: the HTTP status and the gateway's error code ("429 rate_limit_exceeded"), or "200_no_text" for
    a 200 answer without assistant text. The code tells a safety limit (rate_limit_exceeded, no_capacity) from a
    fault (upstream_error, data_loss)."""
    if status == 200 and not ok:
        return "200_no_text"
    return "%d %s" % (status, code) if code else str(status)


# Structure of up to three 200 answers that carried no assistant text, for the report (see shape()).
NO_TEXT = []


def shape(body):
    """Describe an answer's structure without its text: top-level keys, finish_reason, content type and length.

    SECURITY: no content, key or error text is copied into the report, only names, types and lengths (CWE-532).
    """
    choices = body.get("choices") if isinstance(body.get("choices"), list) else []
    c0 = choices[0] if choices and isinstance(choices[0], dict) else {}
    msg = c0.get("message") if isinstance(c0.get("message"), dict) else {}
    content = msg.get("content")
    return {"keys": sorted(str(k)[:32] for k in body)[:16], "choices": len(choices),
            "finish_reason": str(c0.get("finish_reason"))[:32], "content_type": type(content).__name__,
            "content_len": len(content) if isinstance(content, str) else None}


# Up to three scheduler explanations, taken when a chat is refused with no_capacity (see explain()).
EXPLAINED = []


def explain(api, admin, model, when):
    """Ask the gateway why it placed or skipped each node for this model, right after a no_capacity refusal.

    POST /v1/admin/scheduler/explain is a dry run (it reserves nothing). Only names, states, numbers and the
    gateway's own fixed reason strings are kept, each cut to a short length, so the report stays small and holds
    no key or prompt (CWE-532). At most three are taken per run (CWE-400).
    """
    if len(EXPLAINED) >= 3:
        return
    s, body = api.call("POST", "/v1/admin/scheduler/explain", admin, {"model": model})

    def short(v):
        if isinstance(v, (int, float, bool)) or v is None:
            return v
        return str(v)[:120]

    def node(n):
        return {str(k)[:32]: short(v) for k, v in list(n.items())[:24]} if isinstance(n, dict) else short(n)

    EXPLAINED.append({"when": when, "status": s,
                      "candidates": [node(n) for n in (body.get("candidates") or [])[:4]],
                      "excluded": [node(n) for n in (body.get("excluded") or [])[:4]]})


def chat(api, key, model):
    """One chat completion; returns (status, milliseconds, has_text, error code)."""
    t0 = time.monotonic()
    s, body = api.call("POST", "/v1/chat/completions", key, {"model": model, "max_tokens": 16, "messages": PROMPT})
    ms = (time.monotonic() - t0) * 1000
    choices = body.get("choices") if isinstance(body.get("choices"), list) else []
    msg = choices[0].get("message") if choices and isinstance(choices[0], dict) else {}
    ok = bool(isinstance(msg, dict) and isinstance(msg.get("content"), str) and msg.get("content"))
    if s == 200 and not ok and len(NO_TEXT) < 3:
        NO_TEXT.append(dict(shape(body), ms=round(ms, 1)))  # list.append is atomic under the GIL
    return s, ms, ok, error_code(body)


def main():
    ap = argparse.ArgumentParser(description="Measure one node layout through its gateway API.")
    ap.add_argument("--gateway", required=True)
    ap.add_argument("--ca", required=True)
    ap.add_argument("--admin-key-file", required=True)
    ap.add_argument("--model", required=True)
    ap.add_argument("--layout", required=True, help="label: A, B or C")
    ap.add_argument("--approve", action="store_true", help="approve attached nodes that wait for approval")
    ap.add_argument("--seq", type=int, default=20)
    ap.add_argument("--seq-interval-ms", type=int, default=250,
                    help="start sequential chats at most this often (default 250: under the per-key limit)")
    ap.add_argument("--concurrency", type=int, default=8)
    ap.add_argument("--duration", type=int, default=20)
    ap.add_argument("--runs", type=int, default=0, help="code jobs through /v1/runs (0 = skip)")
    ap.add_argument("--wait", type=int, default=180)
    ap.add_argument("--out", required=True)
    a = ap.parse_args()
    ok_model = 0 < len(a.model) <= 128 and all(ch.isalnum() or ch in "._:-/" for ch in a.model)
    if not (ok_model and a.layout in ("A", "B", "C") and 0 <= a.seq <= 500 and 0 <= a.seq_interval_ms <= 10000
            and 1 <= a.concurrency <= MAX_THREADS
            and 0 <= a.duration <= MAX_DURATION_S and 0 <= a.runs <= 100 and 1 <= a.wait <= 900):
        print("bad option value", file=sys.stderr)
        return 2
    try:
        with open(a.admin_key_file, encoding="ascii") as f:
            admin = f.read().strip()
        api = Api(a.gateway, a.ca)
    except (OSError, ValueError) as e:
        print("setup files missing or bad option: " + type(e).__name__, file=sys.stderr)
        return 2

    rep = {"layout": a.layout, "model": a.model, "errors": []}
    t_start = time.monotonic()
    deadline = t_start + a.wait

    # 1. Attach (and approve when the gateway asks for it).
    attached, approved = False, False
    while time.monotonic() < deadline and not approved:
        s, body = api.call("GET", "/v1/admin/nodes/attached", admin)
        nodes = [n for n in (body.get("data") or body.get("nodes") or []) if isinstance(n, dict)]
        if s == 200 and nodes:
            if not attached:
                attached, rep["attach_s"] = True, round(time.monotonic() - t_start, 2)
            waiting = [n for n in nodes if n.get("approved") is False]
            if waiting and a.approve:
                for n in waiting:
                    pid = str(n.get("peer_id", ""))
                    if len(pid) == 40 and all(c in "0123456789abcdef" for c in pid):
                        api.call("POST", "/v1/admin/nodes/approve", admin, {"peer_id": pid})
                continue
            approved = not waiting
        if not approved:
            time.sleep(1)
    if not attached:
        rep["errors"].append("no node attached")

    # 2. Ready: the model is listed.
    ready = False
    while time.monotonic() < deadline and not ready:
        s, body = api.call("GET", "/v1/models", admin)
        ready = s == 200 and any(isinstance(m, dict) and m.get("id") == a.model for m in body.get("data", []))
        if not ready:
            time.sleep(1)
    rep["ready_s"] = round(time.monotonic() - t_start, 2) if ready else None
    if not ready:
        rep["errors"].append("model never listed")
        write(a.out, rep)
        print("layout %s: not ready" % a.layout)
        return 1

    # One throwaway key per client thread, so the gateway's per-key limits (concurrency, rate) measure the same
    # thing in every layout instead of shedding most requests of one shared key.
    keys, kids = [], []
    try:
        for i in range(a.concurrency):
            s, body = api.call("POST", "/v1/admin/keys", admin, {"name": "layout-compare-%s-%d" % (a.layout, i),
                                                                  "models": [a.model], "monthly_token_cap": 10000000})
            if body.get("id"):
                kids.append(body["id"])
            if body.get("key") or body.get("secret"):
                keys.append(body.get("key") or body.get("secret"))
        if len(keys) != a.concurrency:
            rep["errors"].append("user keys: %d of %d (last status %d)" % (len(keys), a.concurrency, s))
            write(a.out, rep)
            return 1
        secret = keys[0]
        # Warm-up: up to 30 s of retries while a node that just attached refuses for capacity; not counted.
        warm_end, warm = time.monotonic() + 30, 0
        while warm < 3 and time.monotonic() < warm_end:
            st, _, ok, code = chat(api, secret, a.model)
            if st == 200 and ok:
                warm += 1
            else:
                if code == "no_capacity":
                    explain(api, admin, a.model, "warm-up")
                time.sleep(1)
        rep["warmup_ok"] = warm

        # 3. Sequential chats, started at most every --seq-interval-ms, so a fast layout measures latency and not
        # the per-key rate limit (5 requests a second, burst 10, by default).
        seq_ms, seq_err = [], {}
        for _ in range(a.seq):
            t_next = time.monotonic() + a.seq_interval_ms / 1000
            st, ms, ok, code = chat(api, secret, a.model)
            if st == 200 and ok:
                seq_ms.append(ms)
            else:
                seq_err[label(st, ok, code)] = seq_err.get(label(st, ok, code), 0) + 1
                if code == "no_capacity":
                    explain(api, admin, a.model, "sequential")
            time.sleep(max(0.0, t_next - time.monotonic()))
        rep["sequential"] = dict(stats(seq_ms), errors=seq_err)

        # 4. Concurrent chats (closed loop).
        lock, conc_ms, conc_err = threading.Lock(), [], {}
        stop_at = time.monotonic() + a.duration

        def worker(key):
            while time.monotonic() < stop_at:
                st, ms, ok, code = chat(api, key, a.model)
                with lock:
                    if st == 200 and ok:
                        conc_ms.append(ms)
                    else:
                        conc_err[label(st, ok, code)] = conc_err.get(label(st, ok, code), 0) + 1
                if st != 200:
                    time.sleep(0.2)

        t0 = time.monotonic()
        threads = [threading.Thread(target=worker, args=(keys[i],), daemon=True)
                   for i in range(a.concurrency if a.duration else 0)]
        for t in threads:
            t.start()
        for t in threads:
            t.join(a.duration + 130)
        elapsed = time.monotonic() - t0
        rep["concurrent"] = dict(stats(conc_ms), threads=len(threads), duration_s=a.duration, errors=conc_err,
                                 ok_rps=round(len(conc_ms) / elapsed, 2) if threads and elapsed else None)

        # 5. Code jobs.
        if a.runs:
            run_ms, run_err = [], {}
            for _ in range(a.runs):
                t0 = time.monotonic()
                st, body = api.call("POST", "/v1/runs", admin, {"steps": [{"argv": ["python3", "-c", "print(1)"]}],
                                                                  "wall_s": 30})
                ms = (time.monotonic() - t0) * 1000
                steps = (body.get("evidence") or {}).get("steps") if isinstance(body.get("evidence"), dict) else None
                out = steps[0].get("stdout", "").strip() if steps and isinstance(steps[0], dict) else ""
                if st == 200 and out == "1":
                    run_ms.append(ms)
                else:
                    run_err[str(st)] = run_err.get(str(st), 0) + 1
            rep["runs"] = dict(stats(run_ms), errors=run_err)
    finally:
        for kid in kids:
            api.call("DELETE", "/v1/admin/keys/" + kid, admin)

    if NO_TEXT:
        rep["no_text_samples"] = NO_TEXT
    if EXPLAINED:
        rep["no_capacity_explained"] = EXPLAINED
    write(a.out, rep)
    sq, cc = rep.get("sequential", {}), rep.get("concurrent", {})
    print("layout %s: attach %ss, ready %ss, seq p50 %s ms, concurrent %s ok/s p95 %s ms%s" % (
        a.layout, rep.get("attach_s"), rep.get("ready_s"), sq.get("p50_ms"), cc.get("ok_rps"), cc.get("p95_ms"),
        ", runs p50 %s ms" % rep["runs"]["p50_ms"] if "runs" in rep else ""))
    return 0


def write(path, rep):
    """Write the report atomically (temporary file and rename, CWE-367)."""
    tmp = path + ".tmp"
    with open(tmp, "w", encoding="utf-8") as f:
        json.dump(rep, f, indent=1, sort_keys=True)
    os.replace(tmp, path)


if __name__ == "__main__":
    sys.exit(main())
