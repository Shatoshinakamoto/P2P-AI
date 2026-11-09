// metrics.ts: Prometheus-format operational metrics for the TypeScript gateway (GET /metrics).
//
// Purpose: the same metrics as the Go gateway (P2P-AI-Gateways/Go/internal/gateway/metrics.go and
// docs/features/gateway-metrics.md), with the same names, labels and buckets, so one dashboard and one set of
// alerts work for every gateway language. Written with no dependency, in the Prometheus text exposition format 0.0.4.
//
// Inputs and trust boundaries:
//   - The scraper is untrusted until it presents GATEWAY_METRICS_TOKEN as a bearer token (checked in server.ts).
//     Without that setting the endpoint answers 404: deny by default.
//   - Request data never becomes a label. Labels come from fixed sets (route classes, status classes) or from the
//     gateway's own error codes, so a client cannot create new time series or read other tenants' data from labels.
//
// Security controls:
//   - CWE-400 / CWE-770: fixed label sets, plus a cap of 64 distinct error codes (more are counted as "other") and of
//     128 latency series.
//   - CWE-200 / CWE-359: no key ids, client IPs, model names, prompts or node endpoints in the output.
//   - CWE-20: latency numbers a node reports (load, prompt evaluation, tokens/s) are untrusted; out-of-range values are
//     dropped (nodeSeconds / observeNodeStats in server.ts, observeLatency below).
//
// Latency metrics (docs/latency-roadmap.md stage 0): dispatch wait, time to first token, the node's first chunk, and
// node-reported load, prompt evaluation and generation speed, labelled only by the gateway's own cluster names. Same
// names, buckets and meaning as the Go gateway.
//
// Dependencies: none (Node.js built-ins only).

/** Upper bounds (seconds) of the request duration histogram, identical to the Go gateway. */
export const DURATION_BUCKETS: readonly number[] = [0.005, 0.025, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30, 60, 120, 300];

/** Upper bounds (tokens per second) of the generation-speed histogram, identical to the Go gateway. */
export const TOKEN_RATE_BUCKETS: readonly number[] = [1, 2, 5, 10, 20, 50, 100, 200, 500, 1000, 2000];

/** Latency metrics (docs/latency-roadmap.md stage 0). Names and help text match the Go gateway. */
export const LAT_DISPATCH = "p2p_gateway_inference_dispatch_seconds";
export const LAT_FIRST_TOKEN = "p2p_gateway_time_to_first_token_seconds";
export const LAT_NODE_FIRST_CHUNK = "p2p_gateway_node_first_chunk_seconds";
export const LAT_NODE_LOAD = "p2p_gateway_node_load_seconds";
export const LAT_NODE_PROMPT_EVAL = "p2p_gateway_node_prompt_eval_seconds";
export const LAT_TOKEN_RATE = "p2p_gateway_generation_tokens_per_second";
const LATENCY_FAMILIES: ReadonlyArray<readonly [string, string]> = [
  [LAT_DISPATCH, "Time from accepting an inference request to handing its final stage to a node: slot reservation, planning, tiered draft stages, attachments. The gateway refuses rather than queues."],
  [LAT_FIRST_TOKEN, "Streamed requests: time from accepting the request to writing the first token to the client, by the cluster of the node that answered."],
  [LAT_NODE_FIRST_CHUNK, "Streamed node attempts: time from sending the request to the first chunk read back, by cluster (network, node queue, model load, prompt evaluation)."],
  [LAT_NODE_LOAD, "Model load time reported by the node (Ollama load_duration), by cluster. Node-reported, clamped."],
  [LAT_NODE_PROMPT_EVAL, "Prompt evaluation time reported by the node (Ollama prompt_eval_duration), by cluster. Node-reported, clamped."],
  [LAT_TOKEN_RATE, "Generation speed reported by the node (eval_count / eval_duration), by cluster. Node-reported, clamped."],
];

/** Cap on distinct {metric, cluster} latency series (CWE-400); cluster names come from GATEWAY_CLUSTERS plus "distributed". */
export const MAX_LATENCY_SERIES = 128;

/** Cap on distinct error-code label values (CWE-400). */
export const MAX_ERROR_CODES = 64;

const INFERENCE = new Set(["/v1/chat/completions", "/api/chat", "/api/generate", "/v1/completions", "/v1/embeddings", "/api/embed", "/api/embeddings"]);
const MODELS = new Set(["/v1/models", "/api/tags", "/api/version", "/api/ps", "/api/show"]);

/**
 * Map a request path to a fixed route class used as a label value.
 * @param p request path (untrusted; never echoed into the output)
 * @returns one of inference, models, admin, nodes, jobs, account, health, metrics, ui, other
 * Security: the result comes from a fixed set, so a client cannot create label values (CWE-400).
 */
export function classifyRoute(p: string): string {
  if (INFERENCE.has(p)) return "inference";
  if (MODELS.has(p) || p.startsWith("/v1/models/")) return "models";
  if (p === "/api/pull" || p.startsWith("/v1/admin/")) return "admin";
  if (p.startsWith("/v1/nodes/")) return "nodes";
  if (p.startsWith("/v1/jobs/")) return "jobs";
  if (p === "/v1/usage" || p === "/v1/status") return "account";
  if (p === "/health") return "health";
  if (p === "/metrics") return "metrics";
  if (p === "/admin" || p.startsWith("/admin/")) return "ui";
  return "other";
}

/** Turn an HTTP status into "2xx".."5xx"; anything outside 200..599 counts as 2xx, as in the Go gateway. */
export function statusClass(code: number): string {
  if (!Number.isInteger(code) || code < 200 || code > 599) return "2xx";
  return `${Math.floor(code / 100)}xx`;
}

/** Format a number the way the Go gateway does: up to 6 decimals, no trailing zeros, no exponent. */
export function formatFloat(v: number): string {
  if (v === Infinity) return "+Inf";
  const s = v.toFixed(6).replace(/0+$/, "").replace(/\.$/, "");
  return s || "0";
}

interface Histogram { buckets: number[]; sum: number; count: number; bounds?: readonly number[]; }

/** Gauges read from the gateway at scrape time. */
export interface MetricGauges {
  inflight: number; nodesOnline: number; nodesTotal: number; sharedState: boolean; version: string; startTimeMs: number;
}

/**
 * In-memory counters for one gateway replica. Node.js runs handlers on one thread, so no locking is needed.
 * Counters reset when the process restarts; Prometheus' rate() and increase() handle that.
 */
export class Metrics {
  requests = new Map<string, number>(); // key `${route}|${statusClass}`
  durations = new Map<string, Histogram>();
  errors = new Map<string, number>();
  authFailures = 0;
  latency = new Map<string, Histogram>(); // key `${metric}|${cluster}` ("" cluster for unlabelled metrics)

  /**
   * Record one latency sample; cluster is "" for unlabelled metrics. A negative, NaN or infinite value is dropped;
   * node-reported values are range-checked by the caller.
   * Security: cluster label values are the gateway's own cluster names, never request data, and the series count is
   * capped (CWE-400).
   */
  observeLatency(name: string, cluster: string, value: number): void {
    if (typeof value !== "number" || !Number.isFinite(value) || value < 0) return;
    const k = `${name}|${cluster}`;
    let h = this.latency.get(k);
    if (!h) {
      if (this.latency.size >= MAX_LATENCY_SERIES) return; // SECURITY: bounded series set (CWE-400)
      const bounds = name === LAT_TOKEN_RATE ? TOKEN_RATE_BUCKETS : DURATION_BUCKETS;
      h = { buckets: bounds.map(() => 0), sum: 0, count: 0, bounds };
      this.latency.set(k, h);
    }
    const i = h.bounds!.findIndex((ub) => value <= ub);
    if (i >= 0) h.buckets[i]++;
    h.sum += value; h.count++;
  }

  /** Record one finished request (route must come from classifyRoute). */
  observeRequest(route: string, status: number, seconds: number): void {
    const k = `${route}|${statusClass(status)}`;
    this.requests.set(k, (this.requests.get(k) ?? 0) + 1);
    let h = this.durations.get(route);
    if (!h) { h = { buckets: DURATION_BUCKETS.map(() => 0), sum: 0, count: 0 }; this.durations.set(route, h); }
    const i = DURATION_BUCKETS.findIndex((ub) => seconds <= ub);
    if (i >= 0) h.buckets[i]++;
    h.sum += seconds; h.count++;
  }

  /** Record an API error code (the gateway's own constants, never request data). */
  observeError(code: string): void {
    if (!this.errors.has(code) && this.errors.size >= MAX_ERROR_CODES) code = "other"; // SECURITY: bounded label set (CWE-400)
    this.errors.set(code, (this.errors.get(code) ?? 0) + 1);
  }

  /** Record a request with a missing or wrong API key, admin key, node token or metrics token. */
  observeAuthFailure(): void { this.authFailures++; }

  /**
   * Render every metric in a stable order (sorted label values), Prometheus text format 0.0.4.
   * Security: label values are route classes, status classes, error codes or the gateway's own version string,
   * never request data; the version is escaped anyway (CWE-74).
   */
  render(g: MetricGauges): string {
    const out: string[] = [];
    const family = (name: string, typ: string, help: string) => out.push(`# HELP ${name} ${help}\n# TYPE ${name} ${typ}\n`);
    const cmp = (a: string, b: string) => (a < b ? -1 : a > b ? 1 : 0);

    family("p2p_gateway_http_requests_total", "counter", "HTTP requests by route class and status class.");
    for (const k of [...this.requests.keys()].sort(cmp)) {
      const [route, code] = k.split("|");
      out.push(`p2p_gateway_http_requests_total{route="${route}",code="${code}"} ${this.requests.get(k)}\n`);
    }
    family("p2p_gateway_http_request_duration_seconds", "histogram", "HTTP request duration by route class, including streamed responses.");
    for (const route of [...this.durations.keys()].sort(cmp)) {
      const h = this.durations.get(route)!;
      let cum = 0;
      DURATION_BUCKETS.forEach((ub, i) => {
        cum += h.buckets[i];
        out.push(`p2p_gateway_http_request_duration_seconds_bucket{route="${route}",le="${formatFloat(ub)}"} ${cum}\n`);
      });
      out.push(`p2p_gateway_http_request_duration_seconds_bucket{route="${route}",le="+Inf"} ${h.count}\n`);
      out.push(`p2p_gateway_http_request_duration_seconds_sum{route="${route}"} ${formatFloat(h.sum)}\n`);
      out.push(`p2p_gateway_http_request_duration_seconds_count{route="${route}"} ${h.count}\n`);
    }
    family("p2p_gateway_errors_total", "counter", "API errors returned, by error code (for example rate_limit_exceeded, concurrency_limit, shared_state_unavailable).");
    for (const code of [...this.errors.keys()].sort(cmp)) out.push(`p2p_gateway_errors_total{code="${code}"} ${this.errors.get(code)}\n`);
    family("p2p_gateway_auth_failures_total", "counter", "Requests with a missing or wrong API key, admin key or metrics token.");
    out.push(`p2p_gateway_auth_failures_total ${this.authFailures}\n`);
    for (const [name, help] of LATENCY_FAMILIES) {
      family(name, "histogram", help);
      const clusters = [...this.latency.keys()].filter((k) => k.startsWith(name + "|")).map((k) => k.slice(name.length + 1)).sort(cmp);
      for (const cluster of clusters) {
        const h = this.latency.get(`${name}|${cluster}`)!;
        const lbl = cluster ? `cluster="${cluster}",` : "";
        const sel = cluster ? `{cluster="${cluster}"}` : "";
        let cum = 0;
        h.bounds!.forEach((ub, i) => { cum += h.buckets[i]; out.push(`${name}_bucket{${lbl}le="${formatFloat(ub)}"} ${cum}\n`); });
        out.push(`${name}_bucket{${lbl}le="+Inf"} ${h.count}\n`);
        out.push(`${name}_sum${sel} ${formatFloat(h.sum)}\n`);
        out.push(`${name}_count${sel} ${h.count}\n`);
      }
    }

    family("p2p_gateway_inflight_requests", "gauge", "Inference requests running on this replica.");
    out.push(`p2p_gateway_inflight_requests ${g.inflight}\n`);
    family("p2p_gateway_nodes", "gauge", "Nodes known to this replica, by state.");
    out.push(`p2p_gateway_nodes{state="online"} ${g.nodesOnline}\n`);
    out.push(`p2p_gateway_nodes{state="offline"} ${g.nodesTotal - g.nodesOnline}\n`);
    family("p2p_gateway_shared_state_enabled", "gauge", "1 when rate limits, keys and usage are shared through Redis (GATEWAY_REDIS_URL).");
    out.push(`p2p_gateway_shared_state_enabled ${g.sharedState ? 1 : 0}\n`);
    family("p2p_gateway_build_info", "gauge", "Gateway version.");
    const v = g.version.replace(/\\/g, "\\\\").replace(/"/g, '\\"').replace(/\n/g, "\\n");
    out.push(`p2p_gateway_build_info{version="${v}"} 1\n`);
    family("p2p_gateway_start_time_seconds", "gauge", "Start time of this replica, Unix seconds.");
    out.push(`p2p_gateway_start_time_seconds ${Math.floor(g.startTimeMs / 1000)}\n`);
    return out.join("");
  }
}
