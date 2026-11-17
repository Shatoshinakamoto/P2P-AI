# P2P-AI Gateway — Go

Implementation of [`../SPEC.md`](../SPEC.md). Standard library only, plus the official Redis client (`github.com/redis/go-redis/v9`) for the optional shared state. See the [universal README](../README.md).

## Build / test / run

```powershell
go build -o gateway.exe ./cmd/gateway
go vet ./...
go test -race ./...             # unit + e2e tests (-race needs a C toolchain; otherwise `go test ./...`)
go test ./internal/gateway -run '^$' -fuzz '^FuzzNodeAttachMessages$' -fuzztime 60s   # one fuzz test; see docs/features/fuzz-testing.md
$env:GATEWAY_ADMIN_KEY='change-me-at-least-16-chars'
$env:GATEWAY_OLLAMA_URL='http://localhost:11434'
./gateway.exe
```

## Configuration
`GATEWAY_*` environment variables per the spec (see [`../.env.example`](../.env.example)).
Native TLS is supported: set both `GATEWAY_TLS_CERT` and `GATEWAY_TLS_KEY` (TLS >= 1.2). Public non-loopback
HTTP is rejected unless `GATEWAY_ALLOW_INSECURE_HTTP=true` is explicitly set for development. Loopback
HTTP remains available. Reverse-proxy termination is also supported; see [`../docs/TLS.md`](../docs/TLS.md).
The certificate and key in `../../decentralized/gateway-core/tests/fixtures/` are test-only and must never be deployed.

## curl examples

```bash
H="Authorization: Bearer $GATEWAY_ADMIN_KEY"
curl -s localhost:8080/health
curl -s -H "$H" localhost:8080/v1/chat/completions -d '{"model":"granite4:3b","messages":[{"role":"user","content":"hi"}]}'
curl -N -H "$H" localhost:8080/api/chat -d '{"model":"granite4:3b","messages":[{"role":"user","content":"hi"}]}'
curl -s -H "$H" localhost:8080/v1/status
curl -s -H "$H" -X POST localhost:8080/v1/admin/keys -d '{"name":"alice","monthly_token_cap":100000}'
curl -s -H "Authorization: Bearer $GATEWAY_METRICS_TOKEN" localhost:8080/metrics   # when GATEWAY_METRICS_TOKEN is set
```

Admin GUI: `http://localhost:8080/admin` (embedded assets): overview, cluster map, live jobs, node approvals, API keys and a config wizard with presets. Every `/v1/admin/*` path needs an admin key before any route runs. See `docs/features/gateway-admin-gui.md` in the repository root.

## Security notes
Multiple replicas: set `GATEWAY_REDIS_URL` (secret; `rediss://` off loopback) to share rate limits, monthly usage, API keys, the node registry, job status and per-key concurrency limits through Redis. Nodes can then register and send heartbeats through any replica behind a load balancer. `GATEWAY_REDIS_MODE=sentinel` or `cluster` uses Redis Sentinel or Redis Cluster. See [docs/features/gateway-shared-state.md](../../docs/features/gateway-shared-state.md).

Monitoring: set `GATEWAY_METRICS_TOKEN` to publish Prometheus metrics at `/metrics`; only that token can read them. See [docs/features/gateway-metrics.md](../../docs/features/gateway-metrics.md).

Trust levels: every node is `private` (the static `GATEWAY_OLLAMA_URL` node), `trusted` or `public`, and a request is
routed only to nodes at or above its key's `min_trust` (or a stricter `X-P2P-Trust` header), never to a lower one
(503 `no_eligible_node`). Enrolled and attached nodes get `GATEWAY_NODE_TRUST`; an approval can carry `trust`; an admin
can change one node with `POST /v1/admin/nodes/{id}/trust`. Settings `GATEWAY_NODE_TRUST` and
`GATEWAY_DEFAULT_MIN_TRUST`; see [docs/features/gateway-trust-levels.md](../../docs/features/gateway-trust-levels.md).

Hash-only key storage, constant-time compares, per-IP/per-key rate limits, lockout, SSRF guard, HMAC-signed node requests,
body caps, no tool execution. Verify with `govulncheck ./...`.
