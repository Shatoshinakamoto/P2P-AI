# P2P-AI-Gateways (Project B)

> Part of [P2P-AI](../README.md). **Use it:** [tutorial part 5](../tutorial.md#5-run-a-gateway-without-docker) · **Docker:** [host a network](../dockers.md#5-host-a-network-the-peer-gateway) · **API:** [gateway routes](../docs/api/gateway.md), [node port](../docs/api/node-port.md) · **Develop:** [per-language guide](../docs/tutorials/language-dev-guide.md)

Gated gateway peer: HTTPS endpoint that authenticates peers/users, rate limits and flood-protects, routes
across configurable tiered clusters (low-end climbing to the high-end apex, plus a special `distributed`
cluster), compresses context between tiers, streams status/progress, meters tokens, and exposes
Ollama- and OpenAI-compatible agentic APIs (tool calls are client-executed; the gateway and nodes never run tools).

The language-neutral contract is [`SPEC.md`](SPEC.md). Each implementation is complete and tested:

| Dir | Stack | Run tests |
|---|---|---|
| [`Python/`](Python/README.md) | aiohttp | `python -m unittest discover -s . -t . -p "test_*.py"` |
| [`TypeScript/`](TypeScript/README.md) | Node, zero deps | `npm test` |
| [`Go/`](Go/README.md) | stdlib | `go test -race ./...` |
| [`Rust/`](Rust/README.md) | axum/tokio | `cargo test` |

All four must also pass the **conformance suite** in [`conformance/`](conformance/): the same 129 requests against each
gateway on loopback with a mock node (`python3 conformance/run.py`; see
[docs/features/gateway-conformance.md](../docs/features/gateway-conformance.md)). A difference between the
gateways is a failing case, not a footnote.

## Parity matrix

| Capability | Python | TypeScript | Go | Rust |
|---|---|---|---|---|
| OpenAI `/v1/chat/completions` (+SSE, usage) | yes | yes | yes | yes |
| Ollama `/api/chat`, `/api/generate`, `/api/tags` (NDJSON) | yes | yes | yes | yes |
| Live `/v1/models` catalog filtered by per-key model allow-lists, `/v1/models/{id}`, ETag | yes | yes | yes | yes |
| OpenAI `/v1/completions`, `/v1/embeddings` | yes | yes | yes | yes |
| Ollama `/api/show`, `/api/ps`, `/api/embed`, `/api/embeddings`, admin `/api/pull` | yes (pull: local Ollama only) | yes (pull: local Ollama only) | yes | yes (pull: local Ollama only) |
| Generation options validated, output capped (`MAX_OUTPUT_TOKENS`) | yes | yes | yes | yes |
| Tool definitions / tool_calls / tool results (client-executed) | yes | yes | yes | yes |
| Undeclared tool calls dropped | yes | yes | yes | yes |
| Node register/heartbeat/deregister, HMAC-signed requests | yes | yes | yes | yes |
| Configurable N clusters, climb + failover | yes | yes | yes | yes |
| Tiered synthesis (compressed context, untrusted notes) | yes | yes | yes | yes |
| Distributed-model cluster | yes | yes | yes | yes |
| Dynamic rebalancing + `/v1/admin/rebalance` | yes | yes | yes | yes |
| gzip between tiers | yes | yes | yes | yes |
| Status/progress streaming (`: p2p` SSE comments) | yes | yes | yes | yes |
| Token metering, monthly quotas, admin unrestricted | yes | yes | yes | yes |
| Hash-only API keys, per-IP/per-key limits, lockout, SSRF guard | yes | yes | yes | yes |
| Trust levels (`private`/`trusted`/`public` nodes, key `min_trust`, `X-P2P-Trust`, no fallback; [feature page](../docs/features/gateway-trust-levels.md)) | yes | yes | yes (also approvals, Redis, workspace copies) | yes |
| Admin GUI `/admin` | yes | yes | yes | yes |
| Native TLS (TLS 1.2+) | yes | yes | yes | yes |
| Automated tests | unit + e2e | unit + e2e | unit + e2e | unit + e2e |

All four were verified against mock nodes; Python and Rust (non-stream) were also exercised against local Ollama (`granite4:3b`).

## Docs
- [`.env.example`](.env.example): all configuration keys.
- [`docs/GUI-PLAN.md`](docs/GUI-PLAN.md), [`docs/LATENCY-SECURITY.md`](docs/LATENCY-SECURITY.md)
- [`docs/TLS.md`](docs/TLS.md), [`docs/CHANGELOG.md`](docs/CHANGELOG.md), [`docs/SECURITY-LOG.md`](docs/SECURITY-LOG.md)

Protocol dirs (`P2P-AI-Distributed/CPP/protocol`, `protocol/control`) are unmodified. The Go gateway signs execution plans with Ed25519 ([docs/features/gateway-plan-signing.md](../docs/features/gateway-plan-signing.md)); gRPC between gateway and workers is a roadmap item.
