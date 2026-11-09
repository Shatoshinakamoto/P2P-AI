# Web app: liveness and inference readiness

## Overview
The web app has two health endpoints, because "is the web app alive" and "can the network answer a chat"
are different questions with different consequences:

| Endpoint | Question | Used by | Fails when |
|---|---|---|---|
| `GET /api/health` | Is the web process up and is its SQLite database working? | Dockerfile `HEALTHCHECK`, Compose `healthcheck`, orchestrator liveness | The process hangs or the database cannot answer `SELECT 1` |
| `GET /api/health/inference` | Can a chat be served right now? | Dashboards, alerting, load balancer readiness for chat traffic | Gateway unreachable, no node online, no model, or (built-in mode) no peer/model/engine |

Before 2026-11-08 there was only `/api/health`, and the Compose health check probed `/` instead. A gateway
outage now never makes Compose restart a healthy web container, and an operator can still see the outage.

## How it works
`/api/health/inference` (`P2P-AI-Web/TypeScript/src/lib/readiness.ts`) checks, depending on the mode:

**Gateway mode** (`GATEWAY_URL` set)
| Check | How | ok when |
|---|---|---|
| `gateway` | `GET {GATEWAY_URL}/health`, 3 s timeout, no credentials | HTTP 200 |
| `nodes` | `nodes_online` from that response | more than 0 (`unknown` if the gateway is down) |
| `models` | `GET {GATEWAY_URL}/v1/models` with the server-side service key | at least one model (`unknown` without `GATEWAY_API_KEY`) |

**Built-in mode**
| Check | ok when |
|---|---|
| `peers` | an active peer is online or degraded |
| `models` | at least one model is served |
| `engine` | simulated engine, or Ollama answers `/api/tags` (only strict `ENGINE_MODE=ollama` fails on an Ollama outage; `auto` falls back to simulated) |

`status` is `ready` (HTTP 200) only when every check is `ok`; `unknown` counts as not ready (fail closed),
HTTP 503 otherwise. Results are cached for 10 seconds and concurrent callers share one probe.

Example responses:
```json
{"status":"ready","mode":"built-in","checks":{"peers":"ok","models":"ok","engine":"ok"},"checked_at":"2026-11-08T07:04:42.004Z"}
{"status":"not_ready","mode":"gateway","checks":{"gateway":"fail","nodes":"unknown","models":"unknown"},"checked_at":"2026-11-08T07:05:08.290Z"}
```

## How it is secure
| Threat | Control | Reference |
|---|---|---|
| Information disclosure to anonymous callers | Verdicts only: no URLs, hostnames, keys, node names or counts; error texts are dropped | CWE-200, CWE-209, ASVS V14.3 |
| Load amplification against the gateway | 10 s cache, one shared in-flight probe, 3 s timeouts, IP rate limit 60/min (`/api/health` 120/min) | CWE-400, NIST SC-5 |
| SSRF | Only operator-configured `GATEWAY_URL` / `OLLAMA_URL` are contacted | CWE-918 |
| Restart storms hiding the real fault | Liveness does not depend on downstream services | NIST SC-6, SI-4 |

## How to use it
```bash
curl -s http://127.0.0.1:3000/api/health             # {"status":"ok","component":"web"}
curl -s -w '%{http_code}\n' http://127.0.0.1:3000/api/health/inference
```
Kubernetes / OpenShift: use `/api/health` for `livenessProbe` and `startupProbe`. Use `/api/health/inference`
for alerting, not as the `readinessProbe`, unless you really want the web UI (including login and admin pages)
taken out of service while inference is down.

## Dependencies
None added.

## Limitations and known risks
* With `TRUST_PROXY=false` (default) the IP rate limit is one shared bucket for all callers, so a flood of
  anonymous probes can rate-limit legitimate monitors too. Put monitors on the internal network or set
  `TRUST_PROXY=true` behind a trusted proxy.
* Readiness is a snapshot up to 10 s old.
* The `nodes` check trusts the gateway's own count of online nodes.

## Troubleshooting
| Symptom | Fix |
|---|---|
| `models: "unknown"` in gateway mode | Set `GATEWAY_API_KEY` (the web service key). |
| `nodes: "fail"` | No node is attached or approved; see [node-approval.md](node-approval.md). |
| `/api/health` 503 | The SQLite file on `/data` is not writable or is corrupt; check the `web_data` volume. |
