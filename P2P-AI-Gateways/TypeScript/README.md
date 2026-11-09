# P2P Gateway — TypeScript (Node ≥ 20, zero runtime dependencies)

Same gateway spec as the other languages: [`../SPEC.md`](../SPEC.md). Built on `node:http(s)`, `fetch`, `node:crypto`, `node:zlib`.

## Build / run / test
```powershell
cd P2P-AI-Gateways\TypeScript
npm install
npm run build
$env:GATEWAY_ADMIN_KEY   = "change-me-at-least-16-chars"
$env:GATEWAY_ENROLL_TOKEN= "enroll-token-at-least-16"
$env:GATEWAY_OLLAMA_URL  = "http://localhost:11434"
npm start                                   # 127.0.0.1:8080
npm test                                    # tsc + node:test, unit + e2e with mock node and TLS
```

## Configuration, commands, curl examples
Identical to the Python README (`GATEWAY_*` variables, same endpoints, headers and admin GUI at `/admin`); see
[`../README.md`](../README.md) and [`../SPEC.md`](../SPEC.md). TLS via both `GATEWAY_TLS_CERT` and
`GATEWAY_TLS_KEY` (min TLS 1.2). Public non-loopback HTTP is rejected unless
`GATEWAY_ALLOW_INSECURE_HTTP=true` is explicitly set for development; loopback HTTP remains available.
Trust levels: nodes are `private` (the `GATEWAY_OLLAMA_URL` node), `trusted` or `public`, and a request only reaches
nodes at or above its key's `min_trust` (or a stricter `X-P2P-Trust` header). Settings `GATEWAY_NODE_TRUST` and
`GATEWAY_DEFAULT_MIN_TRUST`; see [docs/features/gateway-trust-levels.md](../../docs/features/gateway-trust-levels.md).
Monitoring: set `GATEWAY_METRICS_TOKEN` to publish Prometheus metrics at `/metrics`; only that token can read them. Same
metrics as the Go gateway, see [docs/features/gateway-metrics.md](../../docs/features/gateway-metrics.md).

Model catalog: set `GATEWAY_MODEL_CATALOG_FILE` to the operator's allow-list (the Go gateway's file format). Unlisted models
answer 404, and a listed model is served only by the local Ollama when it holds the pinned digest. See
[docs/features/model-catalog.md](../../docs/features/model-catalog.md) section 2.1.

Reverse-proxy termination is also supported; see [`../docs/TLS.md`](../docs/TLS.md). The shared test certificate
is for tests only.

Model catalog, completions, embeddings, show and pull (same formats as the Go gateway, see
[`../../docs/features/gateway-api-routes.md`](../../docs/features/gateway-api-routes.md)):
```bash
# a key limited to some models (names or prefix*); refused models answer 404
curl -s -X POST localhost:8080/v1/admin/keys -H "Authorization: Bearer $ADMIN" -d '{"name":"rag","models":["nomic-embed-text","llama3*"]}'
curl -s localhost:8080/v1/models -H "Authorization: Bearer $KEY"          # live catalog, ETag
curl -s localhost:8080/v1/completions -H "Authorization: Bearer $KEY" -d '{"model":"granite4:3b","prompt":"Say hi","max_tokens":20}'
curl -s localhost:8080/v1/embeddings -H "Authorization: Bearer $KEY" -d '{"model":"nomic-embed-text","input":["a","b"]}'
curl -s localhost:8080/api/show -H "Authorization: Bearer $KEY" -d '{"model":"granite4:3b"}'
# admin: pull into the gateway's own Ollama (GATEWAY_OLLAMA_URL), digest checked
curl -s -X POST localhost:8080/api/pull -H "Authorization: Bearer $ADMIN" -d '{"model":"nomic-embed-text","digest":"sha256:<64 hex>","local":true}'
```
Generation options are range-checked and the output is capped by `GATEWAY_MAX_OUTPUT_TOKENS` (default 4096).

## Security notes
CWE-306/307/770/918/208/639/494; per-key model allow-lists (one check, refused = 404); output length capped; keys hashed (SHA-256); HMAC-signed node requests over the uncompressed body; streaming body cap;
no tool execution; undeclared model tool calls dropped. Dev dependencies only (`typescript`, `@types/node`);
`npm audit` reported 0 vulnerabilities when this was written — re-run `npm audit`.
