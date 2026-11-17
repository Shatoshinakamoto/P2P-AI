# Gateway tracing settings (`GATEWAY_TRACING_*`)

Request tracing of the Go gateway ([features/request-tracing.md](../features/request-tracing.md)).

* **Location:** environment variables of the gateway process. In Compose: `docker-compose.yml` and `deploy/gateway/compose.yml` pass `GATEWAY_TRACING`, `GATEWAY_TRACING_ENDPOINT` and `GATEWAY_TRACING_SAMPLE` through from `.env`; the volunteer stack sets them in `deploy/volunteer/compose.tracing.yml` (`setup.sh --tracing`), or the desktop app's Gateway settings page writes them to `deploy/volunteer/gateway-settings.env`.
* **Format:** `GATEWAY_X=value`. `GATEWAY_TRACING_HEADERS` also accepts `GATEWAY_TRACING_HEADERS_FILE` (a regular file of at most 4 KiB; setting both is an error).
* **Precedence:** Compose `environment:` wins over `env_file:`; the gateway reads each key once at start.
* **Reload:** restart the gateway (`docker compose up -d gateway`). A bad value stops the start with `configuration error: ...` (fail closed); the message never repeats a header value.

| Key | Type | Default | Allowed values | Required | Description | Security impact and recommended value |
|---|---|---|---|---|---|---|
| `GATEWAY_TRACING` | enum | `off` | `off`, `otlp` (any case) | no | `otlp` records spans and sends them to the endpoint; `off` creates no tracer and sends no `traceparent` | Off by default (NIST CM-7). Turn on only with a collector you control or trust. |
| `GATEWAY_TRACING_ENDPOINT` | URL | none | `https://host[:port][/path]`; `http://` only to loopback, `localhost`, a private or link-local IP, or a single-label host name; no user info, query or fragment; at most 512 characters | with `otlp` | OTLP/HTTP base URL; `/v1/traces` is appended unless the URL already ends with it | CWE-918, CWE-319 (NIST SC-8). Use `https` for anything not on the same host or Docker network. |
| `GATEWAY_TRACING_SAMPLE` | number | `1` | `0` to `1` | no | Share of new traces recorded (TraceIdRatioBased) | Lower it on busy gateways to bound volume (CWE-400). `0` still propagates an unsampled `traceparent`. |
| `GATEWAY_TRACING_TRUST_PARENT` | boolean | `false` | `true`, `false`, `1`, `0`, `yes`, `no`, `on`, `off` | no | `true` joins a request to the client's `traceparent` (strictly parsed) and keeps its sampling decision | Keep `false` unless every request comes through your own front end; otherwise clients choose trace ids and sampling (CWE-20). Anything else is a config error. |
| `GATEWAY_TRACING_SERVICE_NAME` | string | `p2p-ai-gateway` | 1-64 characters of `A-Z a-z 0-9 . _ : -` | no | The spans' `service.name` (the resource also carries `service.version` and `service.instance.id` = `GATEWAY_ID`) | Not sensitive. |
| `GATEWAY_TRACING_HEADERS` / `_FILE` | secret | none | `Name=value` pairs separated by commas or newlines; at most 16; names are HTTP tokens of 1-64 characters; values printable ASCII, at most 4,096; not `Host`, `Content-Type`, `Content-Length`, `Transfer-Encoding`, `traceparent` | no | Headers sent with every export, usually a hosted backend's credential | **Secret** (CWE-522, CWE-532): use `_FILE` with a Compose secret, never `.env` or the Gateway settings page. Never logged. |

Related metrics (with `GATEWAY_METRICS_TOKEN`): `p2p_gateway_trace_spans_exported_total`, `p2p_gateway_trace_spans_dropped_total`, `p2p_gateway_trace_export_failures_total` ([gateway-metrics.md](../features/gateway-metrics.md)).

## Annotated example
```bash
# .env next to deploy/gateway/compose.yml (placeholders only)
GATEWAY_TRACING=otlp                                 # opt-in
GATEWAY_TRACING_ENDPOINT=https://otlp.example.org    # your collector; /v1/traces is added
GATEWAY_TRACING_SAMPLE=0.1                           # one new trace in ten
GATEWAY_TRACING_TRUST_PARENT=false                   # ignore clients' traceparent headers
# GATEWAY_TRACING_SERVICE_NAME=p2p-ai-gateway-eu1    # optional, to tell gateways apart
# The credential as a secret file, mounted with Compose `secrets:` (content: Authorization=Bearer <token>):
# GATEWAY_TRACING_HEADERS_FILE=/run/secrets/otlp_headers
```
A collector on the same Compose network needs no TLS and no credential:
```bash
GATEWAY_TRACING=otlp
GATEWAY_TRACING_ENDPOINT=http://jaeger:4318
```
