# Project B -- TODO   ([ ] not started, [~] partial, [x] done)

## Protocol
- [~] control.proto v0.1 drafted (identity, capabilities, typed commands, signed envelope, job events); needs protoc/buf lint + review
- [ ] Version negotiation, plan wire format shared with Project A, resource-policy schema, examples

## Ollama Integration (ADR-014: wrap, don't fork)
- [x] Ollama API types (`types.go`): ChatRequest/Response, GenerateRequest/Response, Tags, Stats, ExecutionMode
- [x] Adapter interface (`adapter.go`): `Adapter` + `MultiAdapter` fallback, `ModelSpec`, `PeerRef`, `StreamEvent`
- [x] LocalOllama adapter (`local.go`): forwards /api/generate + /api/tags to a local Ollama instance
- [x] HTTP handlers (`handler.go`): /api/chat, /api/generate, /api/tags with SSE streaming, size limits, safe errors
- [x] Unit tests (`handler_test.go`): validation, routing, streaming, error mapping, body-size limits
- [ ] Wire handler into gateway HTTP server (main.go / mux mounting)
- [ ] WorkerAdapter: route to remote P2P worker via control plane (signed plan)
- [ ] map_reduce orchestration: shard → dispatch → aggregate → compose across workers
- [ ] pipeline mode: route through Project A's distributed runtime

## Worker
- [~] Policy gate (`worker/internal/policy`): closed op set, digest allowlist, model cap, limits -- written, uncompiled
- [ ] mTLS identity, signed-envelope verification + replay cache, capability/resource monitor, model manager, Ollama/llama.cpp adapter, job executor

## Gateway
- [~] Scheduler (`gateway/internal/scheduler`): affinity, cap, eviction, deterministic ties -- written, uncompiled
- [~] Cluster scheduler (`gateway/internal/cluster/scheduler`): 3-way tiers + apex (≥64-96GB) cluster routing -- written, uncompiled
- [~] Compression config (`gateway/internal/compression/config`): zstd-json-binary, toon-compact, lz4-msgpack -- written, uncompiled
- [x] Ollama-compatible API facade (`gateway/internal/ollama`)
- [ ] Registry, peer auth, heartbeat/topology, queue/priority, failure manager, plan signing, cluster classes
- [ ] Worker-to-gateway Connect stream (gRPC+Protobuf over mTLS)

## Clients
- [ ] CLI, Go/TS/Python SDKs, React admin UI + chat with job-event progress

## Security
- [ ] Threat model, key lifecycle, trust domains, file-chunk/hash cache policy, audit tests, dependency/SBOM scanning in CI
- [x] Ollama integration security documented (docs/features/ollama-integration.md)

## Verification debt
- [ ] Run `go vet`/`go test` and `protoc`/`buf lint` on a machine with the toolchains; record results in TEST_RESULTS.md
