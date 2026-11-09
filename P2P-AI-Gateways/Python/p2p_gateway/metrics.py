"""Prometheus-format operational metrics for the Python gateway (GET /metrics).

Purpose: the same metrics as the Go gateway (P2P-AI-Gateways/Go/internal/gateway/metrics.go and
docs/features/gateway-metrics.md), with the same names, labels and buckets, so one dashboard and one set of alerts
work for every gateway language. Written with the standard library only, in the Prometheus text exposition
format 0.0.4, so no new dependency is needed.

Inputs and trust boundaries:
  - The scraper is untrusted until it presents GATEWAY_METRICS_TOKEN as a bearer token (checked in server.py).
    Without that setting the endpoint answers 404: deny by default.
  - Request data never becomes a label. Labels come from fixed sets (route classes, status classes) or from the
    gateway's own error codes, so a client cannot create new time series or read other tenants' data from labels.

Security controls:
  - CWE-400 / CWE-770: fixed label sets, plus a cap of 64 distinct error codes (more are counted as "other") and of
    128 latency series.
  - CWE-200 / CWE-359: no key ids, client IPs, model names, prompts or node endpoints in the output.
  - CWE-20: latency numbers a node reports (load, prompt evaluation, tokens/s) are untrusted; out-of-range values
    are dropped (node_seconds and observe_node_stats in server.py, observe_latency below).

Latency metrics (docs/latency-roadmap.md stage 0): dispatch wait, time to first token, the node's first chunk, and
node-reported load, prompt evaluation and generation speed, labelled only by the gateway's own cluster names. Same
names, buckets and meaning as the Go gateway.

Dependencies: Python standard library only.
"""
from __future__ import annotations

import threading
from typing import Dict, List, Tuple

#: Upper bounds (seconds) of the request duration histogram, identical to the Go gateway. Chat requests can take
#: minutes on CPU nodes, hence the long tail.
DURATION_BUCKETS: Tuple[float, ...] = (0.005, 0.025, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30, 60, 120, 300)

#: Upper bounds (tokens per second) of the generation-speed histogram, identical to the Go gateway.
TOKEN_RATE_BUCKETS: Tuple[float, ...] = (1, 2, 5, 10, 20, 50, 100, 200, 500, 1000, 2000)

#: Latency metrics (docs/latency-roadmap.md stage 0). Names and help text match the Go gateway.
LAT_DISPATCH = "p2p_gateway_inference_dispatch_seconds"
LAT_FIRST_TOKEN = "p2p_gateway_time_to_first_token_seconds"
LAT_NODE_FIRST_CHUNK = "p2p_gateway_node_first_chunk_seconds"
LAT_NODE_LOAD = "p2p_gateway_node_load_seconds"
LAT_NODE_PROMPT_EVAL = "p2p_gateway_node_prompt_eval_seconds"
LAT_TOKEN_RATE = "p2p_gateway_generation_tokens_per_second"
LATENCY_FAMILIES: Tuple[Tuple[str, str], ...] = (
    (LAT_DISPATCH, "Time from accepting an inference request to handing its final stage to a node: slot reservation, "
                   "planning, tiered draft stages, attachments. The gateway refuses rather than queues."),
    (LAT_FIRST_TOKEN, "Streamed requests: time from accepting the request to writing the first token to the client, "
                      "by the cluster of the node that answered."),
    (LAT_NODE_FIRST_CHUNK, "Streamed node attempts: time from sending the request to the first chunk read back, by "
                           "cluster (network, node queue, model load, prompt evaluation)."),
    (LAT_NODE_LOAD, "Model load time reported by the node (Ollama load_duration), by cluster. Node-reported, clamped."),
    (LAT_NODE_PROMPT_EVAL, "Prompt evaluation time reported by the node (Ollama prompt_eval_duration), by cluster. "
                           "Node-reported, clamped."),
    (LAT_TOKEN_RATE, "Generation speed reported by the node (eval_count / eval_duration), by cluster. Node-reported, "
                     "clamped."),
)

#: Cap on distinct {metric, cluster} latency series (CWE-400). Cluster names come from GATEWAY_CLUSTERS plus
#: "distributed", so the cap is only a backstop.
MAX_LATENCY_SERIES = 128

#: Cap on distinct error-code label values (CWE-400). Codes are constants in the gateway code today; the cap keeps a
#: future dynamic code from growing the series set without bound.
MAX_ERROR_CODES = 64

_INFERENCE = frozenset({"/v1/chat/completions", "/api/chat", "/api/generate", "/v1/completions", "/v1/embeddings",
                        "/api/embed", "/api/embeddings"})
_MODELS = frozenset({"/v1/models", "/api/tags", "/api/version", "/api/ps", "/api/show"})


def classify_route(path: str) -> str:
    """Map a request path to a fixed route class used as a label value.

    Args:
        path: the request path (untrusted, never echoed into the output).
    Returns:
        One of inference, models, admin, nodes, jobs, account, health, metrics, ui, other.
    Security: the result comes from a fixed set, so a client cannot create label values (CWE-400).
    """
    if path in _INFERENCE:
        return "inference"
    if path in _MODELS or path.startswith("/v1/models/"):
        return "models"
    if path == "/api/pull" or path.startswith("/v1/admin/"):
        return "admin"
    if path.startswith("/v1/nodes/"):
        return "nodes"
    if path.startswith("/v1/jobs/"):
        return "jobs"
    if path in ("/v1/usage", "/v1/status"):
        return "account"
    if path == "/health":
        return "health"
    if path == "/metrics":
        return "metrics"
    if path == "/admin" or path.startswith("/admin/"):
        return "ui"
    return "other"


def status_class(code: int) -> str:
    """Turn an HTTP status into "2xx".."5xx"; anything outside 200..599 counts as 2xx, as in the Go gateway."""
    if code < 200 or code > 599:
        return "2xx"
    return f"{code // 100}xx"


def format_float(v: float) -> str:
    """Format a number the way the Go gateway does: up to 6 decimals, no trailing zeros, no exponent."""
    if v == float("inf"):
        return "+Inf"
    s = f"{v:.6f}".rstrip("0").rstrip(".")
    return s or "0"


class Metrics:
    """In-memory counters for one gateway replica. All methods are thread-safe.

    Counters reset when the process restarts; Prometheus' rate() and increase() handle that.
    """

    def __init__(self) -> None:
        self._lock = threading.Lock()
        self.requests: Dict[Tuple[str, str], int] = {}
        # route -> (per-bucket counts, not cumulative; sum; count)
        self.durations: Dict[str, List] = {}
        self.errors: Dict[str, int] = {}
        self.auth_failures = 0
        # (latency metric, cluster or "") -> [per-bucket counts, sum, count, bounds]
        self.latency: Dict[Tuple[str, str], List] = {}

    def observe_latency(self, name: str, cluster: str, value: float) -> None:
        """Record one latency sample; cluster is "" for unlabelled metrics.

        A negative, NaN or infinite value is dropped; node-reported values are range-checked by the caller.
        Security: cluster label values are the gateway's own cluster names, never request data, and the series count
        is capped (CWE-400).
        """
        if not isinstance(value, (int, float)) or value != value or value < 0 or value == float("inf"):
            return
        with self._lock:
            k = (name, cluster)
            h = self.latency.get(k)
            if h is None:
                if len(self.latency) >= MAX_LATENCY_SERIES:
                    return  # SECURITY: bounded series set (CWE-400)
                bounds = TOKEN_RATE_BUCKETS if name == LAT_TOKEN_RATE else DURATION_BUCKETS
                h = [[0] * len(bounds), 0.0, 0, bounds]
                self.latency[k] = h
            for i, ub in enumerate(h[3]):
                if value <= ub:
                    h[0][i] += 1
                    break
            h[1] += value
            h[2] += 1

    def observe_request(self, route: str, status: int, seconds: float) -> None:
        """Record one finished request (route must come from classify_route)."""
        with self._lock:
            k = (route, status_class(status))
            self.requests[k] = self.requests.get(k, 0) + 1
            h = self.durations.get(route)
            if h is None:
                h = [[0] * len(DURATION_BUCKETS), 0.0, 0]
                self.durations[route] = h
            for i, ub in enumerate(DURATION_BUCKETS):
                if seconds <= ub:
                    h[0][i] += 1
                    break
            h[1] += seconds
            h[2] += 1

    def observe_error(self, code: str) -> None:
        """Record an API error code (the gateway's own constants, never request data)."""
        with self._lock:
            if code not in self.errors and len(self.errors) >= MAX_ERROR_CODES:
                code = "other"  # SECURITY: bounded label set (CWE-400)
            self.errors[code] = self.errors.get(code, 0) + 1

    def observe_auth_failure(self) -> None:
        """Record a request with a missing or wrong API key, admin key, node token or metrics token."""
        with self._lock:
            self.auth_failures += 1

    def render(self, *, inflight: int, nodes_online: int, nodes_total: int, shared_state: bool, version: str,
               start_time: float) -> str:
        """Render every metric in a stable order (sorted label values), Prometheus text format 0.0.4.

        Gauges are passed in by the caller because they are read from the gateway at scrape time.
        Security: label values are route classes, status classes, error codes or the gateway's own version string,
        never request data, so no escaping of client input is needed (CWE-74).
        """
        out: List[str] = []

        def family(name: str, typ: str, help_: str) -> None:
            out.append(f"# HELP {name} {help_}\n# TYPE {name} {typ}\n")

        with self._lock:
            family("p2p_gateway_http_requests_total", "counter", "HTTP requests by route class and status class.")
            for (route, code) in sorted(self.requests):
                out.append(f'p2p_gateway_http_requests_total{{route="{route}",code="{code}"}} {self.requests[(route, code)]}\n')
            family("p2p_gateway_http_request_duration_seconds", "histogram",
                   "HTTP request duration by route class, including streamed responses.")
            for route in sorted(self.durations):
                buckets, total, count = self.durations[route]
                cum = 0
                for i, ub in enumerate(DURATION_BUCKETS):
                    cum += buckets[i]
                    out.append(f'p2p_gateway_http_request_duration_seconds_bucket{{route="{route}",le="{format_float(ub)}"}} {cum}\n')
                out.append(f'p2p_gateway_http_request_duration_seconds_bucket{{route="{route}",le="+Inf"}} {count}\n')
                out.append(f'p2p_gateway_http_request_duration_seconds_sum{{route="{route}"}} {format_float(total)}\n')
                out.append(f'p2p_gateway_http_request_duration_seconds_count{{route="{route}"}} {count}\n')
            family("p2p_gateway_errors_total", "counter",
                   "API errors returned, by error code (for example rate_limit_exceeded, concurrency_limit, shared_state_unavailable).")
            for code in sorted(self.errors):
                out.append(f'p2p_gateway_errors_total{{code="{code}"}} {self.errors[code]}\n')
            family("p2p_gateway_auth_failures_total", "counter",
                   "Requests with a missing or wrong API key, admin key or metrics token.")
            out.append(f"p2p_gateway_auth_failures_total {self.auth_failures}\n")
            for name, help_ in LATENCY_FAMILIES:
                family(name, "histogram", help_)
                for cluster in sorted(c for (n, c) in self.latency if n == name):
                    buckets, total, count, bounds = self.latency[(name, cluster)]
                    lbl = f'cluster="{cluster}",' if cluster else ""
                    cum = 0
                    for i, ub in enumerate(bounds):
                        cum += buckets[i]
                        out.append(f'{name}_bucket{{{lbl}le="{format_float(ub)}"}} {cum}\n')
                    out.append(f'{name}_bucket{{{lbl}le="+Inf"}} {count}\n')
                    sel = f'{{cluster="{cluster}"}}' if cluster else ""
                    out.append(f"{name}_sum{sel} {format_float(total)}\n")
                    out.append(f"{name}_count{sel} {count}\n")

        family("p2p_gateway_inflight_requests", "gauge", "Inference requests running on this replica.")
        out.append(f"p2p_gateway_inflight_requests {inflight}\n")
        family("p2p_gateway_nodes", "gauge", "Nodes known to this replica, by state.")
        out.append(f'p2p_gateway_nodes{{state="online"}} {nodes_online}\n')
        out.append(f'p2p_gateway_nodes{{state="offline"}} {nodes_total - nodes_online}\n')
        family("p2p_gateway_shared_state_enabled", "gauge",
               "1 when rate limits, keys and usage are shared through Redis (GATEWAY_REDIS_URL).")
        out.append(f"p2p_gateway_shared_state_enabled {1 if shared_state else 0}\n")
        family("p2p_gateway_build_info", "gauge", "Gateway version.")
        # SECURITY: the version is a constant in the gateway code; quotes and backslashes are escaped anyway.
        v = version.replace("\\", "\\\\").replace('"', '\\"').replace("\n", "\\n")
        out.append(f'p2p_gateway_build_info{{version="{v}"}} 1\n')
        family("p2p_gateway_start_time_seconds", "gauge", "Start time of this replica, Unix seconds.")
        out.append(f"p2p_gateway_start_time_seconds {int(start_time)}\n")
        return "".join(out)
