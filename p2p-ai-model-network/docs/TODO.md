# Project B -- TODO   ([ ] not started, [~] partial, [x] done)

## Protocol
- [x] control.proto v0.1 (identity, capabilities, typed commands, signed envelope, job events) compiles and passes `buf lint`; `buf breaking` guards field numbers and JSON names (2026-11-08). Service renamed `GatewayService`.
- [ ] Version negotiation, plan wire format shared with Project A, resource-policy schema, examples

## Ollama Integration (ADR-014: wrap, don't fork)
The facade that was written here (`gateway/internal/ollama`: types, adapters, handlers, tests) never compiled and was
removed with the legacy gateway on 2026-11-08. The Ollama-compatible API now lives in all four gateways in
`../P2P-AI-Gateways/` (see its SPEC.md). Open work is tracked in `../../docs/MASTER-TODO.md`.
- [ ] map_reduce orchestration: shard → dispatch → aggregate → compose across workers
- [ ] pipeline mode: route through Project A's distributed runtime

## Worker
- [x] Policy gate: closed op set, digest allowlist, model cap, limits. The legacy `worker/internal/policy` copy was removed 2026-11-08; the rules are in every node (`P2P-AI-Nodes`, shared vectors in `spec/vectors.json`)
- [ ] mTLS identity, signed-envelope verification + replay cache, capability/resource monitor, model manager, Ollama/llama.cpp adapter, job executor

## Gateway
Removed 2026-11-08. The legacy `gateway/` (scheduler, cluster scheduler, compression config, Ollama facade) never
compiled. Registry, peer auth, heartbeats, tiers, plan signing and queues are in `../P2P-AI-Gateways/`. The scheduler's
ideas (model affinity, caps, eviction) are tracked in `../../docs/MASTER-TODO.md` section 6; the old code can be read
in git history at commit `d3d57a6` (the last `main` that still had it).
- [ ] Worker-to-gateway Connect stream (gRPC+Protobuf over mTLS)

## Clients
- [ ] CLI, Go/TS/Python SDKs, React admin UI + chat with job-event progress

## Security
- [ ] Threat model, key lifecycle, trust domains, file-chunk/hash cache policy, audit tests, dependency/SBOM scanning in CI

## Verification debt
- [x] `buf build`/`buf lint` for `control.proto` in `scripts/lint-all.*` and a CI job (2026-11-08)
