# Project B -- p2p-ai-model-network -- Memory
Goal: a secure open-source P2P network where workers (GPU/CPU) offer inference and a gateway schedules jobs behind an
Ollama-compatible API. Sibling: `../distributed-ai-model-network` (C++ runtime that splits ONE model across GPUs).
Languages (per subsystem): Protobuf protocol; Go gateway/worker/CLI; C++ native adapters; TypeScript+React web.
Architecture: "Workers execute. Gateway decides. Clients consume." Control plane: gRPC+Protobuf over mTLS;
public API: HTTPS (Ollama-compatible). Frontend never talks to workers. Gateway is NOT a single point of trust:
workers enforce policy independently (ADR-006). No arbitrary remote execution (typed commands only).
Distribution levels: (1) request distribution, (2) model-instance distribution -- build these first;
(3) one model across remote GPUs lives in Project A and is not required for v1.
Aggregate VRAM is never one pool; UI must say so.
Status (2026-11-08): the gateway code that was written here (scheduler, cluster scheduler, compression config, Ollama
facade) never compiled and was removed; the gateways are now `../P2P-AI-Gateways/` (Go reference, Python, TypeScript,
Rust) and the nodes `../P2P-AI-Nodes/`. Still here: `web/`, `control.proto` (linted;
the `worker/` policy gate was removed 2026-11-08, its rules live in the nodes), `cli/peer-agent.mjs` and the future PostgreSQL schema. Decisions: `../docs/DECISIONS.md`.
Open work: `../docs/MASTER-TODO.md`.
