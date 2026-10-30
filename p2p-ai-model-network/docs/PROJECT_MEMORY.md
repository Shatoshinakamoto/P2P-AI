# Project B -- p2p-ai-model-network -- Memory
Goal: a secure open-source P2P network where workers (GPU/CPU) offer inference and a gateway schedules jobs behind an
Ollama-compatible API. Sibling: `../distributed-ai-model-network` (C++ runtime that splits ONE model across GPUs).
Languages (per subsystem): Protobuf protocol; Go gateway/worker/CLI; C++ native adapters; TypeScript+React web.
Architecture: "Workers execute. Gateway decides. Clients consume." Control plane: gRPC+Protobuf over mTLS;
public API: HTTPS (Ollama-compatible). Frontend never talks to workers. Gateway is NOT a single point of trust:
workers enforce policy independently (ADR-006). No arbitrary remote execution (typed commands only).
Distribution levels: (1) request distribution, (2) model-instance distribution -- build these first;
(3) one model across remote GPUs lives in Project A and is not required for v1.
Aggregate VRAM is never one pool; UI must say so. Status v0.1.0: protocol draft, scheduler (affinity, model cap,
eviction), worker policy gate, **Ollama-compatible API facade** (types, adapter
interface, LocalOllama adapter, HTTP handlers, SSE streaming), **cluster scheduler**
(3-way tiers + apex ≥64-96GB routing), **compression config** (zstd-json-binary,
toon-compact, lz4-msgpack). NOT done: networking/mTLS, signing, registry, UI,
adapters beyond LocalOllama, map_reduce/pipeline orchestration.
