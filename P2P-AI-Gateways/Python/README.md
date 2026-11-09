# P2P Gateway — Python (aiohttp)

Gated gateway peer (Project B). Implements [`../SPEC.md`](../SPEC.md): HTTPS-capable endpoint, API-key auth,
rate limiting / flood protection, tiered N-cluster routing + distributed 4th cluster, prompt compression,
streamed status/ETA, token metering (admin unlimited, users capped), OpenAI- and Ollama-compatible agentic API.
Tool calls are **client-executed**; neither the gateway nor contributor nodes execute tools.

## Build / run / test
```powershell
cd P2P-AI-Gateways\Python
pip install -r requirements.txt            # aiohttp only
$env:GATEWAY_ADMIN_KEY   = "change-me-at-least-16-chars"
$env:GATEWAY_ENROLL_TOKEN= "enroll-token-at-least-16"
$env:GATEWAY_OLLAMA_URL  = "http://localhost:11434"   # optional built-in local node
python -m p2p_gateway                       # listens on 127.0.0.1:8080
python -m unittest discover -s . -t . -p "test_*.py"   # unit + e2e with mock node, including TLS
$env:GATEWAY_TEST_OLLAMA_MODEL="granite4:3b"; python -m unittest tests.test_ollama_live   # live Ollama
```

## Configuration
All settings are `GATEWAY_*` environment variables; see [`../SPEC.md`](../SPEC.md) §1 and [`../.env.example`](../.env.example).
Weak/missing secrets abort startup. TLS: set both `GATEWAY_TLS_CERT` and `GATEWAY_TLS_KEY` (TLS ≥ 1.2).
Public non-loopback HTTP is rejected unless `GATEWAY_ALLOW_INSECURE_HTTP=true` is explicitly set for
development; loopback HTTP remains available. Reverse-proxy termination is also supported; see
[`../docs/TLS.md`](../docs/TLS.md). The shared test certificate is for tests only.
Trust levels: nodes are `private` (the `GATEWAY_OLLAMA_URL` node), `trusted` or `public`, and a request only reaches
nodes at or above its key's `min_trust` (or a stricter `X-P2P-Trust` header). Settings `GATEWAY_NODE_TRUST` and
`GATEWAY_DEFAULT_MIN_TRUST`; see [docs/features/gateway-trust-levels.md](../../docs/features/gateway-trust-levels.md).

Monitoring: set `GATEWAY_METRICS_TOKEN` to publish Prometheus metrics at `/metrics`; only that token can read them. Same
metrics as the Go gateway, see [docs/features/gateway-metrics.md](../../docs/features/gateway-metrics.md).

Model catalog: set `GATEWAY_MODEL_CATALOG_FILE` to the operator's allow-list (the Go gateway's file format). Unlisted models
answer 404, and a listed model is served only by the local Ollama when it holds the pinned digest. See
[docs/features/model-catalog.md](../../docs/features/model-catalog.md) section 2.1.

## Commands (curl)
```bash
# admin: create a capped user key (secret shown once)
curl -s -X POST localhost:8080/v1/admin/keys -H "Authorization: Bearer $ADMIN" -d '{"name":"alice","monthly_token_cap":100000}'
# OpenAI-compatible
curl -s localhost:8080/v1/chat/completions -H "Authorization: Bearer $KEY" -d '{"model":"granite4:3b","messages":[{"role":"user","content":"hi"}]}'
# Ollama-compatible (NDJSON stream)
curl -N localhost:8080/api/chat -H "Authorization: Bearer $KEY" -d '{"model":"granite4:3b","messages":[{"role":"user","content":"hi"}]}'
# usage, status, rebalance, node enrollment
curl -s localhost:8080/v1/usage -H "Authorization: Bearer $KEY"
curl -s localhost:8080/v1/status -H "Authorization: Bearer $ADMIN"
curl -s -X POST localhost:8080/v1/admin/rebalance -H "Authorization: Bearer $ADMIN"
curl -s -X POST localhost:8080/v1/nodes/register -H "Authorization: Bearer $ENROLL" -d '{"name":"n1","kind":"gpu","vram_gb":24,"endpoint":"http://10.0.0.5:11434","models":["llama3:8b"]}'
```
Headers: `X-P2P-Mode: climb|tiered`, `X-P2P-Cluster: distributed`. Admin GUI: `http://127.0.0.1:8080/admin`.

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
Standards: ASVS V2/V4/V5/V13, CWE-306/307/770/918/208/200/639/494, NIST AC-3, AC-6, IA-5, SC-5, SC-13, SI-7. Keys stored as SHA-256 hashes;
node requests HMAC-signed; client credentials never forwarded; SSRF checks on node endpoints; state file mode 0600.
Dependency: aiohttp 3.14.5 (live CVE lookup not performed — run `pip-audit -r requirements.txt`).
`gui/admin_dashboard.py` is the older optional tkinter dashboard; the web GUI at `/admin` supersedes it.
