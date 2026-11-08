# P2P-AI Gateway — Rust

Implementation of [`../SPEC.md`](../SPEC.md) (axum 0.7 + tokio + reqwest). Native TLS uses pinned `axum-server`
with rustls. See the [universal README](../README.md) for the parity matrix.

## Build / test / run

```powershell
cargo build --release
cargo test                      # mock-node e2e, unit, and native TLS tests
$env:GATEWAY_ADMIN_KEY='change-me-at-least-16-chars'
$env:GATEWAY_OLLAMA_URL='http://localhost:11434'   # optional local node
cargo run --release
```

## Configuration

All settings are `GATEWAY_*` environment variables, identical to the spec (see [`../.env.example`](../.env.example)).
`GATEWAY_ADMIN_KEY` (>=16 chars) is required.

**TLS:** set both `GATEWAY_TLS_CERT` and `GATEWAY_TLS_KEY` for native TLS (TLS 1.2+). Public non-loopback
HTTP is rejected unless `GATEWAY_ALLOW_INSECURE_HTTP=true` is explicitly set for development; loopback HTTP
remains available. Reverse-proxy termination is also supported; see [`../docs/TLS.md`](../docs/TLS.md).
The shared test certificate is for tests only. Outbound HTTPS to nodes uses the platform TLS stack.

Trust levels: nodes are `private` (the `GATEWAY_OLLAMA_URL` node), `trusted` or `public`, and a request only reaches
nodes at or above its key's `min_trust` (or a stricter `X-P2P-Trust` header). Settings `GATEWAY_NODE_TRUST` and
`GATEWAY_DEFAULT_MIN_TRUST`; see [docs/features/gateway-trust-levels.md](../../docs/features/gateway-trust-levels.md).

Monitoring: set `GATEWAY_METRICS_TOKEN` to publish Prometheus metrics at `/metrics`; only that token can read them. Same
metrics as the Go gateway, see [docs/features/gateway-metrics.md](../../docs/features/gateway-metrics.md).

## curl examples

```bash
H="Authorization: Bearer $GATEWAY_ADMIN_KEY"
curl -s localhost:8080/health
curl -s -H "$H" localhost:8080/v1/chat/completions -d '{"model":"granite4:3b","messages":[{"role":"user","content":"hi"}]}'
curl -N -H "$H" localhost:8080/api/chat -d '{"model":"granite4:3b","messages":[{"role":"user","content":"hi"}]}'
curl -s -H "$H" localhost:8080/v1/status
curl -s -H "$H" -X POST localhost:8080/v1/admin/keys -d '{"name":"alice","monthly_tokens":100000}'
```

Admin GUI: `http://localhost:8080/admin`.

## Security notes
Keys stored as SHA-256 hashes; constant-time enroll-token compare; per-IP and per-key limits; auth-failure lockout;
SSRF guard on node endpoints; HMAC-signed node requests; client credentials never forwarded; tools never executed by the gateway.
Verify dependencies with `cargo audit`.
