"""Latency baseline: send fixed chat requests to a gateway and summarise its latency histograms.

Purpose: latency stage 0 (docs/latency-roadmap.md, MASTER-TODO section 11) measures before it tunes.
This script is the measuring step. It is run by ``scripts/p2p.py docker-p2p --latency-baseline N``
against the isolated test stack, and can be run by hand against any test gateway. It:

1. reads ``GET /metrics`` once before it starts;
2. creates a throwaway API key limited to the model, sends N streamed and N non-streamed
   ``/v1/chat/completions`` requests with fixed prompts, one at a time, and times each from the
   client side (time to first token for streams, total time for both);
3. reads ``GET /metrics`` again, subtracts the first reading, and reports count, mean, p50 and p95
   of each latency histogram per label set (``p2p_gateway_*`` names in
   docs/features/gateway-metrics.md), with the same bucket interpolation as Prometheus'
   ``histogram_quantile``;
4. deletes the key, prints a table and writes the numbers as JSON (``--out``).

Inputs and trust boundaries:
- ``--gateway`` URL: must be http on a loopback host, or https. The admin key and metrics token are
  sent there, so any other target is refused (CWE-319, CWE-918).
- Environment: ``GATEWAY_ADMIN_KEY`` (used only to create and delete the throwaway key) and
  ``GATEWAY_METRICS_TOKEN`` (only for ``/metrics``). Both are secrets: never printed, logged or
  written to the output (CWE-532).
- Gateway answers are untrusted: bodies are read with size caps (CWE-400), the metrics text is
  parsed with a strict pattern for the six allow-listed families only (CWE-20), and no answer text
  is copied into the output except numbers.

Security controls: allow-listed target URL, secrets only from the environment, bounded reads,
strict parsing, the key limited to one model and deleted in a ``finally`` block (NIST AC-6, AC-2).

Exit codes: 0 when every request succeeded and the gateway recorded the samples (dispatch, time to
first token, node first chunk and the node-reported generation speed); 1 when a request failed or a
histogram that must fill stayed empty; 2 for a bad option or missing environment.

Dependencies: Python standard library only.
"""
import argparse
import http.client
import json
import math
import os
import re
import sys
import time
import urllib.parse

# The six latency histograms of latency stage 0 (docs/features/gateway-metrics.md).
FAMILIES = (
    "p2p_gateway_inference_dispatch_seconds",
    "p2p_gateway_time_to_first_token_seconds",
    "p2p_gateway_node_first_chunk_seconds",
    "p2p_gateway_node_load_seconds",
    "p2p_gateway_node_prompt_eval_seconds",
    "p2p_gateway_generation_tokens_per_second",
)
# These must gain samples in a passing run. The node-reported load and prompt-evaluation times are
# reported but not required: Ollama may leave a field out when it is 0 (a prompt fully cached).
REQUIRED = (
    "p2p_gateway_inference_dispatch_seconds",
    "p2p_gateway_time_to_first_token_seconds",
    "p2p_gateway_node_first_chunk_seconds",
    "p2p_gateway_generation_tokens_per_second",
)
# Fixed prompts, so runs on different machines or commits compare like with like.
PROMPTS = (
    "Count from 1 to 10, separated by spaces.",
    "Name three primary colors in one short sentence.",
)
MAX_TOKENS = 32
MAX_METRICS_BYTES = 4 << 20  # SECURITY: cap on the /metrics body (CWE-400)
MAX_BODY_BYTES = 1 << 20  # SECURITY: cap on any other answer (CWE-400)
MAX_REQUESTS = 200

# One sample line of a histogram family: name_suffix{labels} value. Strict: only the six families,
# only bucket/sum/count, a label block of name="value" pairs without escapes, a plain number.
SAMPLE = re.compile(
    r"^(" + "|".join(FAMILIES) + r")_(bucket|sum|count)"
    r"(?:\{((?:[a-z_]+=\"[^\"\\]{0,128}\",?){0,4})\})? "
    r"([0-9.eE+-]{1,32}|\+Inf)$"
)
LABEL = re.compile(r"([a-z_]+)=\"([^\"\\]{0,128})\"")


def check_gateway_url(url):
    """Return the parsed gateway URL, or raise ValueError.

    :param url: the --gateway value.
    SECURITY: secrets are sent to this URL, so only https, or http on a loopback host, is allowed
    (CWE-319: no cleartext credentials over a network; CWE-918: no arbitrary targets). No user
    info, query or fragment.
    """
    u = urllib.parse.urlsplit(url)
    if u.scheme not in ("http", "https") or not u.hostname or u.username or u.password or u.query or u.fragment:
        raise ValueError("--gateway must be http(s)://host[:port] with no user info, query or fragment")
    if u.scheme == "http" and u.hostname not in ("127.0.0.1", "localhost", "::1"):
        raise ValueError("plain http is allowed only on a loopback host; use https otherwise")
    return u


class Gateway:
    """Minimal HTTP client for one gateway. Each call opens its own connection (no shared state)."""

    def __init__(self, url, timeout):
        self.u = url
        self.timeout = timeout

    def _conn(self):
        port = self.u.port or (443 if self.u.scheme == "https" else 80)
        cls = http.client.HTTPSConnection if self.u.scheme == "https" else http.client.HTTPConnection
        # SECURITY: HTTPSConnection uses the default context, which verifies the certificate and host name.
        return cls(self.u.hostname, port, timeout=self.timeout)

    def call(self, method, path, token, body=None, limit=MAX_BODY_BYTES):
        """Send one request; return (status, bytes). The token is sent only as a Bearer header."""
        c = self._conn()
        try:
            data = None if body is None else json.dumps(body).encode()
            headers = {"Authorization": "Bearer " + token, "Content-Type": "application/json"}
            c.request(method, path, body=data, headers=headers)
            r = c.getresponse()
            return r.status, r.read(limit + 1)[:limit]
        finally:
            c.close()

    def stream_chat(self, token, body):
        """Send a streamed chat request; return (status, seconds to first token, total seconds)."""
        c = self._conn()
        t0 = time.monotonic()
        first = None
        try:
            c.request("POST", "/v1/chat/completions", body=json.dumps(body).encode(),
                      headers={"Authorization": "Bearer " + token, "Content-Type": "application/json"})
            r = c.getresponse()
            if r.status != 200:
                r.read(MAX_BODY_BYTES)
                return r.status, None, time.monotonic() - t0
            read = 0
            while True:
                line = r.readline(65536)
                if not line:
                    break
                read += len(line)
                if read > MAX_BODY_BYTES:  # SECURITY: bounded stream (CWE-400)
                    break
                text = line.strip()
                if not text.startswith(b"data:") or text == b"data: [DONE]":
                    continue
                if first is None:
                    try:
                        delta = json.loads(text[5:])["choices"][0].get("delta", {})
                    except (ValueError, KeyError, IndexError, TypeError, AttributeError):
                        continue
                    if delta.get("content") or delta.get("tool_calls"):
                        first = time.monotonic() - t0
            return 200, first, time.monotonic() - t0
        finally:
            c.close()


def parse_metrics(text):
    """Return {(family, labels-without-le): {"buckets": {le: v}, "sum": v, "count": v}} for the six families.

    SECURITY: untrusted text; lines that do not match the strict pattern are ignored (CWE-20).
    """
    out = {}
    for line in text.splitlines():
        m = SAMPLE.match(line)
        if not m:
            continue
        family, kind, labels, value = m.groups()
        try:
            v = float(value)
        except ValueError:
            continue
        if not math.isfinite(v) or v < 0:
            continue
        lab = dict(LABEL.findall(labels or ""))
        le = lab.pop("le", None)
        key = (family, tuple(sorted(lab.items())))
        h = out.setdefault(key, {"buckets": {}, "sum": 0.0, "count": 0.0})
        if kind == "bucket":
            if le is None:
                continue
            h["buckets"][le] = v
        else:
            h[kind] = v
    return out


def diff(after, before):
    """Subtract the first reading from the second, per series and bucket (counters only grow)."""
    out = {}
    for key, h in after.items():
        b = before.get(key, {"buckets": {}, "sum": 0.0, "count": 0.0})
        out[key] = {
            "buckets": {le: max(0.0, v - b["buckets"].get(le, 0.0)) for le, v in h["buckets"].items()},
            "sum": max(0.0, h["sum"] - b["sum"]),
            "count": max(0.0, h["count"] - b["count"]),
        }
    return out


def quantile(q, buckets):
    """Prometheus histogram_quantile: linear interpolation inside the bucket that holds rank q*count.

    :param q: 0 < q < 1. :param buckets: {le: cumulative count}, including "+Inf".
    Returns None for an empty histogram.
    """
    bounds = sorted(((math.inf if le == "+Inf" else float(le)), v) for le, v in buckets.items())
    if not bounds or bounds[-1][1] <= 0:
        return None
    rank = q * bounds[-1][1]
    prev_bound, prev_count = 0.0, 0.0
    for bound, count in bounds:
        if count >= rank:
            if math.isinf(bound):
                return prev_bound  # above the last finite bucket: its bound, as Prometheus does
            if count == prev_count:
                return bound
            return prev_bound + (bound - prev_bound) * (rank - prev_count) / (count - prev_count)
        prev_bound, prev_count = bound, count
    return prev_bound


def pct(values, q):
    """Nearest-rank percentile of a list of client-side times (None when empty)."""
    if not values:
        return None
    s = sorted(values)
    return s[min(len(s) - 1, max(0, math.ceil(q * len(s)) - 1))]


def summarise(hists):
    """Turn histogram deltas into rows: family, labels, count, mean, p50 and p95."""
    rows = []
    for (family, labels), h in sorted(hists.items()):
        n = h["count"]
        rows.append({
            "family": family,
            "labels": dict(labels),
            "count": int(n),
            "mean": (h["sum"] / n) if n else None,
            "p50": quantile(0.5, h["buckets"]),
            "p95": quantile(0.95, h["buckets"]),
        })
    return rows


def fmt(v):
    """Four significant digits, or "-" for no value."""
    return "-" if v is None else f"{v:.4g}"


def main(argv=None):
    p = argparse.ArgumentParser(description="Latency baseline against a test gateway (docs/commands/latency-baseline.md)")
    p.add_argument("--gateway", required=True, help="gateway base URL: http on loopback, or https")
    p.add_argument("--model", required=True, help="model to request")
    p.add_argument("--requests", type=int, default=20, help=f"streamed and non-streamed requests each, 1-{MAX_REQUESTS} (default 20)")
    p.add_argument("--timeout", type=float, default=300.0, help="seconds per request, 1-3600 (default 300)")
    p.add_argument("--out", help="write the numbers as JSON to this file")
    a = p.parse_args(argv)
    try:
        url = check_gateway_url(a.gateway)
    except ValueError as e:
        print(e, file=sys.stderr)
        return 2
    if not 1 <= a.requests <= MAX_REQUESTS or not 1 <= a.timeout <= 3600:
        print(f"--requests must be 1-{MAX_REQUESTS} and --timeout 1-3600", file=sys.stderr)
        return 2
    if not re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9._:/-]{0,199}", a.model):
        print("invalid model name", file=sys.stderr)
        return 2
    # SECURITY: secrets come from the environment only, never from argv (visible in process lists).
    admin, mtoken = os.environ.get("GATEWAY_ADMIN_KEY", ""), os.environ.get("GATEWAY_METRICS_TOKEN", "")
    if not admin or not mtoken:
        print("GATEWAY_ADMIN_KEY and GATEWAY_METRICS_TOKEN must be set", file=sys.stderr)
        return 2
    g = Gateway(url, a.timeout)

    status, raw = g.call("GET", "/metrics", mtoken, limit=MAX_METRICS_BYTES)
    if status != 200:
        print(f"GET /metrics answered {status}: is GATEWAY_METRICS_TOKEN set on the gateway?", file=sys.stderr)
        return 1
    before = parse_metrics(raw.decode("utf-8", "replace"))

    status, raw = g.call("POST", "/v1/admin/keys", admin, {"name": "latency-baseline", "models": [a.model]})
    try:
        k = json.loads(raw)
        key, key_id = k["key"], k["id"]
    except (ValueError, KeyError, TypeError):
        print(f"could not create the throwaway API key (status {status})", file=sys.stderr)
        return 1
    if not isinstance(key, str) or not isinstance(key_id, str) or not re.fullmatch(r"[A-Za-z0-9_-]{1,128}", key_id):
        print("unexpected key answer", file=sys.stderr)
        return 1
    failures, ttft, stream_total, plain_total = 0, [], [], []
    try:
        for i in range(a.requests):
            body = {"model": a.model, "messages": [{"role": "user", "content": PROMPTS[i % len(PROMPTS)]}],
                    "max_tokens": MAX_TOKENS, "temperature": 0}
            st, first, total = g.stream_chat(key, dict(body, stream=True))
            if st != 200 or first is None:
                failures += 1
            else:
                ttft.append(first)
                stream_total.append(total)
            t0 = time.monotonic()
            st, _ = g.call("POST", "/v1/chat/completions", key, dict(body, stream=False))
            if st != 200:
                failures += 1
            else:
                plain_total.append(time.monotonic() - t0)
    finally:
        # SECURITY: the throwaway key never outlives the run (NIST AC-2).
        g.call("DELETE", "/v1/admin/keys/" + key_id, admin)

    status, raw = g.call("GET", "/metrics", mtoken, limit=MAX_METRICS_BYTES)
    if status != 200:
        print(f"GET /metrics answered {status} after the run", file=sys.stderr)
        return 1
    rows = summarise(diff(parse_metrics(raw.decode("utf-8", "replace")), before))
    client = {
        "stream_ttft_seconds": {"p50": pct(ttft, 0.5), "p95": pct(ttft, 0.95), "count": len(ttft)},
        "stream_total_seconds": {"p50": pct(stream_total, 0.5), "p95": pct(stream_total, 0.95), "count": len(stream_total)},
        "non_stream_total_seconds": {"p50": pct(plain_total, 0.5), "p95": pct(plain_total, 0.95), "count": len(plain_total)},
    }
    result = {"schema": 1, "model": a.model, "requests_each": a.requests, "max_tokens": MAX_TOKENS,
              "failed_requests": failures, "client": client, "gateway": rows}

    print(f"Latency baseline: {a.requests} streamed + {a.requests} non-streamed requests, model {a.model}")
    print(f"{'client measurement':48} {'count':>6} {'p50':>9} {'p95':>9}")
    for name, v in client.items():
        print(f"{name:48} {v['count']:>6} {fmt(v['p50']):>9} {fmt(v['p95']):>9}")
    print(f"{'gateway histogram':48} {'count':>6} {'mean':>9} {'p50':>9} {'p95':>9}  labels")
    for r in rows:
        lab = ",".join(f"{k}={v}" for k, v in r["labels"].items())
        print(f"{r['family'][12:]:48} {r['count']:>6} {fmt(r['mean']):>9} {fmt(r['p50']):>9} {fmt(r['p95']):>9}  {lab}")
    if a.out:
        with open(a.out, "w", encoding="utf-8") as f:
            json.dump(result, f, indent=2)
    missing = [f for f in REQUIRED if not any(r["family"] == f and r["count"] > 0 for r in rows)]
    if failures or missing:
        print(f"FAIL: {failures} failed requests; no samples in: {', '.join(missing) or 'none'}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
