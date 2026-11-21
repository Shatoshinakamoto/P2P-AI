# Gateway structured logs and request ids (all four gateways)

## 1. Overview
The Go gateway writes one **access log line per request**. Each line carries a **request id** that the gateway generates and returns to the client as `X-Request-Id`, so a client, an operator and a node can all point at the same request. With `GATEWAY_LOG_FORMAT=json` every log line is one JSON object, ready for Loki, ELK, CloudWatch or journald without a parser.

Before 2026-11-08 the gateway logged only free-text events (node attach, approvals, state file errors) and nothing per request, so an operator could not answer "who called what, and what happened" from the logs.

## 2. How it works
```mermaid
flowchart LR
  c[Client] -->|request, optional X-Request-Id| h[handle]
  h -->|new id req-16hex, kept in the request context| ri[(reqInfo)]
  a[auth] -->|key id| ri
  i[infer] -->|model, job id| ri
  p[postNode] -->|node, tier, attempts| ri
  p -->|X-Request-Id: gateway id| n[HTTP node]
  h -->|X-Request-Id: gateway id| c
  h -->|when the request ends| l[access log line]
  ri --> l
```
* Code: `P2P-AI-Gateways/Go/internal/gateway/logging.go`, hooks in `server.go` (`handle`, `auth`, `infer`, `postNode`) and `cmd/gateway/main.go` (`SetupLogging`).
* `handle` creates the request's id (`req-` plus 16 hex characters from `crypto/rand`) and sets it on the response before any handler runs, so even a refused request returns it.
* Handlers add what they learn: the API key id after authentication (also when the role check then refuses it), the model and job id in inference, and the node, tier and attempt count each time a node is tried.
* When the request ends (including streams and panics), one line is written:

| Field | When | Meaning |
|---|---|---|
| `request_id` | always | Gateway-generated id, the same as the response's `X-Request-Id`. |
| `method`, `route`, `path` | always | `route` is a fixed class (`inference`, `models`, `admin`, `nodes`, `jobs`, `account`, `ui`, `health`, `metrics`, `other`). `path` is cut to 128 bytes, without the query string. |
| `status`, `duration_ms` | always | Final status (200 when the handler wrote nothing) and wall time. Streams are measured to their end. |
| `client_ip` | always | The TCP peer. Behind `ingress` or another proxy this is the proxy's address. |
| `client_request_id` | client sent a valid `X-Request-Id` | The client's own id, kept apart from the gateway's (see section 3). |
| `trace_id` | the request is traced (`GATEWAY_TRACING=otlp`, sampled) | Its OpenTelemetry trace id ([request-tracing.md](request-tracing.md)). Go gateway only. |
| `key_id` | after authentication | The API key's id, never the key. |
| `error_code` | on an error | The gateway's error code (`unauthenticated`, `forbidden`, `rate_limit_exceeded`, `no_capacity`, ...). |
| `job_id`, `model` | inference | The job (same as `X-P2P-Job-Id`) and the requested model. |
| `node`, `tier`, `node_attempts` | a node was called | The last node tried, its tier, and how many nodes were tried (failover). |
| `failover_wait`, `failover_wait_ms` | a chat request waited after a node fault | How the wait for a node that was only full ended (`node_found` or `gave_up`) and how long it took ([gateway-scheduler.md](gateway-scheduler.md) section 2.3). Go gateway only. |
| `level` | always | `INFO` below 400, `WARN` for 4xx, `ERROR` for 5xx. |

* HTTP-registered nodes receive the gateway's id as `X-Request-Id` next to `X-P2P-Job-Id`. Attached nodes (node port) get the job id inside the signed command and, since 2026-11-21, the gateway's request id as `gateway_request_id` in `run_inference` (NODE-SPEC 12). Never the client's id.
* **On the node (2026-11-21, all five languages, NODE-SPEC 12):** each node writes `job <job id> accepted (gateway request <req id>)` when it takes a `run_inference` job, and `job <job id> ended: completed` (or `ended: error <code>`) when it posts the job's terminal event. To follow one request: take `X-Request-Id` from the client's answer (or `request_id` from the gateway's access line), grep the node's log for it to find the job id, then grep the job id for its end. The node keeps the id only when it matches `[A-Za-z0-9._:-]{1,64}` and logs ids and codes only, never content.
* `GATEWAY_LOG_FORMAT=json` calls `slog.SetDefault` with a JSON handler at start, so the gateway's existing `log.Printf` messages also become JSON objects (`{"time":...,"level":"INFO","msg":"node attach: ..."}`). The default `text` keeps the familiar `2026/11/08 04:40:00 INFO request request_id=... status=200 ...` form.

Example (JSON, one line, wrapped here):
```json
{"time":"2026-11-08T04:41:07Z","level":"INFO","msg":"request","request_id":"req-2b0cd39b600a1fdb","method":"POST",
 "route":"inference","path":"/v1/chat/completions","status":200,"duration_ms":1003,"client_ip":"10.0.3.7",
 "key_id":"kb86a93efab","job_id":"job-9ef56d15650372fa","model":"llama3.2:1b","node":"alice-gpu-04503a",
 "tier":"edge","node_attempts":1}
```

## 3. How it is secure
| Threat | Control | Reference |
|---|---|---|
| Prompts, answers or credentials end up in logs | Bodies, `Authorization`, `x-api-key`, query strings, tokens and seeds are never logged; key ids are (they are not secrets). Tests check that the admin key, a user key, a wrong key, the enrollment token, a prompt, an answer and a query-string value never appear. | CWE-532, CWE-359, NIST AU-9 |
| Log injection (fake lines, broken JSON) | The client's `X-Request-Id` must match `[A-Za-z0-9._:-]{1,64}` or it is dropped; every other value is escaped by slog in both formats | CWE-117 |
| Header injection toward nodes | Only the gateway's own id is forwarded, never the client's | CWE-113 |
| A client makes its requests look like someone else's | The client id is logged as `client_request_id` and never replaces `request_id` | NIST AU-3 (correct source of each record) |
| No audit trail of access denials | Every 401, 403 and 429 is a `WARN` line with its error code, client IP and, when the key was recognised, its id; turning the access log off needs an explicit `GATEWAY_ACCESS_LOG=false`, and any other value is a config error | NIST AU-2, AU-3, AU-12; CLAUDE.md section 3 |
| Log flooding from probes | Successful `/health` and `/metrics` requests are not logged | CWE-400, CWE-779 |
| Panic details leak to clients | The panic is logged with the request id; the client gets a plain 500 | CWE-209 |

Following these controls does not make a deployment compliant with any standard by itself; that needs an assessment.

## 4. How to use it
1. Pick the format. In the root `docker-compose.yml` both settings pass through from `.env`:
   ```
   GATEWAY_LOG_FORMAT=json     # or text (default)
   GATEWAY_ACCESS_LOG=true     # default; false turns the per-request lines off
   ```
2. Follow the log: `docker compose logs -f gateway`. With JSON, filter with `jq`:
   ```bash
   docker compose logs --no-log-prefix gateway | jq -c 'select(.msg=="request" and .status>=400)'
   ```
3. Trace one request: the client reads `X-Request-Id` from the response (`curl -si ...`), and the operator searches for it. For inference, `job_id` also appears in `GET /v1/jobs/{id}` and in the node's request headers.
4. Keep the logs per your retention policy (NIST AU-11) and restrict who can read them: they show client IPs and key ids.

## 5. Dependencies
Go standard library only (`log/slog`, Go 1.21+; the module uses Go 1.26). No new package, so nothing new to check for CVEs. `govulncheck` was not run in this session. The TypeScript gateway uses only Node's built-in `node:crypto` (`randomBytes`) and `JSON.stringify`; no package was added and no live CVE scan (`npm audit`) was run for that change. The Rust gateway uses `serde_json`, `rand` (OS CSPRNG) and tokio's `task_local!`, all already in `Cargo.lock`; no crate was added and `cargo audit` was not run for that change.

## 6. Limitations and known risks
* **All four gateways, not yet the nodes.** The Python gateway (2026-11-10, `logsetup.py`) has `GATEWAY_LOG_FORMAT`, `GATEWAY_ACCESS_LOG`, `X-Request-Id` and the access line with the fields `request_id`, `client_request_id`, `method`, `route`, `path`, `status`, `duration_ms`, `client_ip`, `key_id` and `error_code`; it has no `job_id`, `model`, `node`, `tier` or `node_attempts` yet, and does not forward the id to nodes. The TypeScript gateway (2026-11-11, `src/logging.ts`, hooks in `src/server.ts` and `src/main.ts`) has both settings, `X-Request-Id` on every response, the full field list including `job_id`, `model`, `node`, `tier` and `node_attempts`, and forwards only its own id to HTTP nodes. In JSON mode its other messages (`console.log/info/warn/error`) become `{"time","level","msg"}` objects, and an unhandled error is logged as name and message with the request id, without a stack. The Rust gateway (2026-11-11, `src/logging.rs`, hooks in `src/server.rs`) has the same settings, `X-Request-Id`, full field list and forwarding; its line is written when the response body ends (streams included), and its free-text messages become `{"time","level","msg"}` objects in JSON mode. A panic in a Rust handler closes the connection without an access line. The five nodes still log free text (not JSON); since 2026-11-21 they log the gateway request id of each `run_inference` job and every job's outcome (NODE-SPEC 12). Ollama itself never sees the id: the node-to-Ollama hop is tied by the node's job lines and time.
* `client_ip` is the TCP peer. Behind `ingress` it is the proxy. Forwarded headers are not trusted, on purpose; a trusted-proxy setting would be needed to log the real client.
* Free-text messages (`node attach: ...`) are JSON objects in JSON mode but keep their details inside `msg`, not as separate fields.
* Tracing: with `GATEWAY_TRACING=otlp` (Go gateway, since 2026-11-17) each access line of a traced request also has `trace_id` (32 hex characters, generated by the gateway), the id of its trace in the collector ([request-tracing.md](request-tracing.md)).
* An access log line is written when the request ends, so a request that never ends (a stuck stream) shows up only at its timeout.

## 7. Troubleshooting
| Symptom | Cause and fix |
|---|---|
| Gateway exits with `GATEWAY_LOG_FORMAT must be text or json` | Use one of the two values (case does not matter). |
| Gateway exits with `GATEWAY_ACCESS_LOG must be true or false` | Use `true`/`false` (also `1`/`0`, `yes`/`no`, `on`/`off`). |
| No `request` lines | `GATEWAY_ACCESS_LOG=false` is set, or you only call `/health`, which is not logged while it succeeds. |
| `client_request_id` missing although the client sent one | The value had a character outside `[A-Za-z0-9._:-]` or was longer than 64 characters. |
| Every request shows the same `client_ip` | The gateway sits behind `ingress` or a proxy; see section 6. |
