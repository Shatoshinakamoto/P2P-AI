# P2P-AI Gateway — Rust

Implementation of [`../SPEC.md`](../SPEC.md) (axum 0.7 + tokio + reqwest). See the [universal README](../README.md) for the parity matrix.

## Build / test / run

```powershell
cargo build --release
cargo test                      # 16 tests: mock-node e2e + unit
$env:GATEWAY_ADMIN_KEY='change-me-at-least-16-chars'
$env:GATEWAY_OLLAMA_URL='http://localhost:11434'   # optional local node
cargo run --release
```

## Configuration

All settings are `GATEWAY_*` environment variables, identical to the spec (see [`../.env.example`](../.env.example)).
`GATEWAY_ADMIN_KEY` (>=16 chars) is required.

**TLS:** the Rust gateway has no native TLS; `GATEWAY_TLS_CERT/KEY` are rejected at startup.
Terminate TLS at a reverse proxy (nginx, Caddy, HAProxy) and bind the gateway to loopback.
The proxy should also enforce header-read timeouts (slowloris protection).
Outbound HTTPS to nodes uses the platform TLS stack.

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
