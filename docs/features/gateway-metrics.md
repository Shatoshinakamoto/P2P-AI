# Gateway metrics (`GET /metrics`)

## 1. Overview
Every gateway (Go, Python, TypeScript and Rust) publishes operational metrics in the Prometheus text format at `GET /metrics`, with the same metric names, labels and buckets, so one dashboard and one set of alerts work for all of them. Go came first; the Python, TypeScript and Rust gateways followed on 2026-11-08. Operators can watch the following without reading logs:
* request rates and error codes;
* latency;
* in-flight load and node health;
* authentication failures, which are a sign of credential guessing.

Any Prometheus-compatible scraper works: Prometheus, Grafana Agent or Alloy, VictoriaMetrics, or the OpenTelemetry Collector's Prometheus receiver.

The endpoint is **off by default**. It exists only when `GATEWAY_METRICS_TOKEN` is set, and only that token can read it.

## 2. How it works
```mermaid
flowchart LR
  c[Clients] --> h[handle: status-recording writer]
  h --> r[route]
  h -->|route class, status class, duration| m[(Metrics in memory)]
  r -->|error code| m
  s[Scraper] -->|GET /metrics, Bearer METRICS_TOKEN| e[serveMetrics]
  e --> m
  e -->|gauges read at scrape time| g[registry, in-flight count]
```
* Every request goes through `handle()`, which wraps the response writer to record the status code. When the request ends, `handle()` records the route class, the status class and the duration. Streaming responses are measured until the stream ends. The wrapper forwards `Flush`, so streaming is unchanged.
* Every API error records its error code, which is a constant from the gateway's code, never request data.
* Gauges (in-flight requests, nodes, shared state) are read at scrape time.
* Counters live in memory, per replica. They reset when the process restarts, which Prometheus handles: `rate()` and `increase()` detect counter resets.

### Metrics
| Name | Type | Labels | Meaning |
|---|---|---|---|
| `p2p_gateway_http_requests_total` | counter | `route`, `code` | Requests by route class and status class (`2xx` to `5xx`). |
| `p2p_gateway_http_request_duration_seconds` | histogram | `route` | Request duration, including streamed responses. Buckets: 5 ms, 25 ms, 100 ms, 250 ms, 500 ms, 1, 2.5, 5, 10, 30, 60, 120 and 300 s. |
| `p2p_gateway_errors_total` | counter | `code` | API errors by code, for example `unauthenticated`, `rate_limit_exceeded`, `concurrency_limit`, `quota_exceeded`, `no_capacity`, `no_eligible_node` (no node at the required trust level), `shared_state_unavailable`, `locked_out`. At most 64 distinct codes; any more are counted as `other`. |
| `p2p_gateway_auth_failures_total` | counter | none | Requests with a missing or wrong API key, admin key or metrics token. |
| `p2p_gateway_inflight_requests` | gauge | none | Inference requests running on this replica. |
| `p2p_gateway_nodes` | gauge | `state` (`online`, `offline`) | Nodes this replica knows, including the static local Ollama node. |
| `p2p_gateway_scheduler_nodes` | gauge | `state` (`ready`, `busy`, `provisioning`, `draining`, `quarantined`, `offline`) | Nodes by scheduler state ([gateway-scheduler.md](gateway-scheduler.md)). Go gateway. |
| `p2p_gateway_scheduler_device_memory_gb` | gauge | `kind` (`total`, `reserved`) | GPU (or 80% RAM for CPU nodes) memory of online nodes, summed per device, and the part held by resident or reserved models. Go gateway. |
| `p2p_gateway_scheduler_quarantines_total` | counter | none | Times a node was quarantined after 3 failures in a row. Go gateway. |
| `p2p_gateway_scheduler_idle_unloads_total` | counter | none | Models released by the idle-TTL policy. Go gateway. |
| `p2p_gateway_model_provisioning` | gauge | none | Signed `load_model` commands in progress ([model-catalog.md](model-catalog.md)). Go gateway. |
| `p2p_gateway_scheduler_shared_reservations_total` | counter | `result` = `no_room`, `unavailable` | Only with `GATEWAY_REDIS_URL`. `no_room`: a shared node was skipped because its GPU is full across replicas. `unavailable`: Redis could not answer, so the placement used this replica's ledger alone ([gateway-scheduler.md](gateway-scheduler.md) section 2.8). Go gateway. |
| `p2p_gateway_shared_state_enabled` | gauge | none | 1 when `GATEWAY_REDIS_URL` is in use. |
| `p2p_gateway_build_info` | gauge | `version` | Always 1; carries the gateway version. |
| `p2p_gateway_start_time_seconds` | gauge | none | Start time of this replica (Unix seconds). |
| `go_goroutines` | gauge | none | Goroutines in the process. **Go gateway only.** |

In the Python, TypeScript and Rust gateways `p2p_gateway_shared_state_enabled` is always 0, because they have no Redis support (`GATEWAY_REDIS_URL` is Go only).

Route classes: `inference` (`/v1/chat/completions`, `/api/chat`, `/api/generate`), `models` (`/v1/models`, `/api/tags`, `/api/version`), `admin` (`/v1/admin/*`), `nodes` (`/v1/nodes/*`), `jobs` (`/v1/jobs/*`), `runs` (`/v1/runs`, Go gateway only, see [sandbox-runner.md](sandbox-runner.md)), `files` (`/v1/files*`, `/v1/uploads*`, `/v1/artifacts*`, `/v1/exports`), `projects` (`/v1/projects*`, `/v1/sessions/*`), `account` (`/v1/usage`, `/v1/status`), `health`, `metrics`, `ui` (`/admin`), `other`.

## 3. How it is secure
| Concern | Control | Reference |
|---|---|---|
| Anyone reading operational data | Off unless `GATEWAY_METRICS_TOKEN` is set (404 otherwise). The token is compared in constant time | CWE-306, CWE-208, NIST AC-3 |
| Guessing the token | A wrong token counts as an authentication failure and feeds the per-IP lockout (`GATEWAY_AUTH_FAIL_LIMIT`) | CWE-307 |
| A scraper credential that can do more than scrape | The metrics token opens `/metrics` only. API keys and the admin key do not open `/metrics`. Start-up refuses a metrics token shorter than 16 characters or equal to the admin key or the enrollment token | NIST AC-6 (least privilege) |
| Leaking tenant or request data | No key IDs, client IPs, model names, prompts or node endpoints in the output. Labels come from fixed sets | CWE-200, CWE-359 |
| Unbounded memory from label values (cardinality attack) | Route and status classes are fixed sets; error codes are capped at 64 | CWE-400, CWE-770 |
| Cached copies | `Cache-Control: no-store` | ASVS V8.2 |

The token is a secret: deliver it from a secrets manager. The scraper must reach the gateway over TLS (native TLS or a TLS-terminating proxy) whenever it is not on the same host or a private network.

## 4. How to use it
```bash
# Gateway side (the value comes from your secrets manager)
export GATEWAY_METRICS_TOKEN="$(python3 -c 'import secrets; print(secrets.token_urlsafe(32))')"

# Check it by hand
curl -s -H "Authorization: Bearer $GATEWAY_METRICS_TOKEN" http://127.0.0.1:8080/metrics | head
```
Prometheus scrape configuration (the token in a file readable only by Prometheus):
```yaml
scrape_configs:
  - job_name: p2p-gateway
    scheme: https                       # or http on a private network / loopback
    authorization:
      type: Bearer
      credentials_file: /etc/prometheus/secrets/p2p-gateway-metrics-token
    static_configs:
      - targets: ["gateway.internal:8080"]
```
Root compose stack: export `GATEWAY_METRICS_TOKEN` before `docker compose up`. The gateway port is bound to loopback.

Useful queries:
* Error rate: `sum(rate(p2p_gateway_http_requests_total{code="5xx"}[5m])) / sum(rate(p2p_gateway_http_requests_total[5m]))`
* p95 inference latency: `histogram_quantile(0.95, sum by (le) (rate(p2p_gateway_http_request_duration_seconds_bucket{route="inference"}[5m])))`
* Credential guessing: `rate(p2p_gateway_auth_failures_total[5m]) > 1`
* Redis trouble: `increase(p2p_gateway_errors_total{code="shared_state_unavailable"}[5m]) > 0`

## 5. Dependencies
None added in any language. Each gateway writes the exposition format with its own standard library:

| Gateway | File | Library |
|---|---|---|
| Go | `P2P-AI-Gateways/Go/internal/gateway/metrics.go` | Go standard library |
| Python | `P2P-AI-Gateways/Python/p2p_gateway/metrics.py` | Python standard library (`threading`) |
| TypeScript | `P2P-AI-Gateways/TypeScript/src/metrics.ts` | none (Node.js built-ins) |
| Rust | `P2P-AI-Gateways/Rust/src/metrics.rs` | Rust standard library; the body wrapper in `server.rs` uses `futures-util`, already a dependency |

How each one measures a streamed response until its end: Go wraps the response writer; Python and TypeScript record after the handler returns, which for a stream is after its last chunk; Rust counts a response with a known length at once and, for a streamed one, attaches a guard to the body that records when the body has produced its last chunk, or when the client goes away.

## 6. Limitations and known risks
* Metrics are per replica. Scrape every replica, and aggregate in queries.
* No per-model or per-key metrics, on purpose: those labels would come from request data. Per-key usage is available to admins at `GET /v1/admin/usage`.
* No tracing and no structured (JSON) logs yet (NEXT_TODO P3).
* `go_goroutines` exists only in the Go gateway; the other three have no process-runtime gauge yet.
* The route classes cover the routes each gateway has today. A route added later counts as `other` until it is added to `classifyRoute` / `classify_route` in every language.

## 7. Troubleshooting
| Symptom | Cause and fix |
|---|---|
| `404` from `/metrics` | `GATEWAY_METRICS_TOKEN` is not set on this replica. |
| `401` from `/metrics` | Wrong token, or an API key or the admin key was sent. Use the metrics token. |
| `429 locked_out` | Too many failed authentications from the scraper's IP (often a wrong token). Fix the token and wait 60 s. |
| Start-up error `GATEWAY_METRICS_TOKEN must be at least 16 characters` or `must differ from GATEWAY_ADMIN_KEY` | Generate a separate random token. |
| A gap in counters after a deploy | Counters reset when the process restarts; use `rate()` or `increase()`, which handle resets. |
