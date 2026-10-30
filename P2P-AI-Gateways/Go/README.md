# P2P-AI Gateway — Go

Implementation of [`../SPEC.md`](../SPEC.md), standard library only. See the [universal README](../README.md).

## Build / test / run

```powershell
go build -o gateway.exe ./cmd/gateway
go vet ./...
go test -race ./...             # 17 tests (-race needs a C toolchain; otherwise `go test ./...`)
$env:GATEWAY_ADMIN_KEY='change-me-at-least-16-chars'
$env:GATEWAY_OLLAMA_URL='http://localhost:11434'
./gateway.exe
```

## Configuration
`GATEWAY_*` environment variables per the spec (see [`../.env.example`](../.env.example)).
Native TLS is supported: set `GATEWAY_TLS_CERT` and `GATEWAY_TLS_KEY` (TLS >= 1.2).

## curl examples

```bash
H="Authorization: Bearer $GATEWAY_ADMIN_KEY"
curl -s localhost:8080/health
curl -s -H "$H" localhost:8080/v1/chat/completions -d '{"model":"granite4:3b","messages":[{"role":"user","content":"hi"}]}'
curl -N -H "$H" localhost:8080/api/chat -d '{"model":"granite4:3b","messages":[{"role":"user","content":"hi"}]}'
curl -s -H "$H" localhost:8080/v1/status
curl -s -H "$H" -X POST localhost:8080/v1/admin/keys -d '{"name":"alice","monthly_tokens":100000}'
```

Admin GUI: `http://localhost:8080/admin` (embedded assets).

## Security notes
Hash-only key storage, constant-time compares, per-IP/per-key rate limits, lockout, SSRF guard, HMAC-signed node requests,
body caps, no tool execution. Verify with `govulncheck ./...`.
