# P2P-AI — Distributed AI Inference Network

**Pool GPU and CPU power from many computers to run AI models (Ollama-style) through one secure gateway.**

> **Status: early development, not production ready.** The gateway/API, frontend, node implementations and a host-based real-Ollama gateway × node matrix have recorded local test coverage. That is not proof of production deployment, multi-machine model sharding, GPU execution across peers, or a green cross-platform CI matrix. See [STATUS.md](STATUS.md) for dated evidence and [docs/REQUIREMENTS_TRACEABILITY.md](docs/REQUIREMENTS_TRACEABILITY.md) for the requirement-level audit.

## In plain English

People with spare GPUs/CPUs run **P2P-AI-Nodes**. A single trusted **P2P-AI-Gateways** server accepts user requests, protects the network from floods, groups nodes into clusters of similar strength and sends work up a ladder of clusters until the strongest ("apex") cluster writes the final answer. A fourth cluster can split **one** huge model across many machines. Users talk to it through an Ollama-compatible API and a web chat. New to the words? Read the [glossary](docs/glossary.md).

```mermaid
flowchart LR
  User --> Gateway[P2P-AI-Gateways]
  Gateway --> Tiers[Tier 1 > 2 > 3 clusters] --> Apex[Apex >= 64 GB VRAM]
  Gateway --> Dist[4th: distributed model cluster]
  Nodes[P2P-AI-Nodes] --- Tiers
  Nodes --- Dist
```

The required single-node provider request path is:

```mermaid
flowchart TD
  Client[User / API client] --> Web[Web frontend]
  Web --> Gateway[P2P-AI Gateway]
  Gateway --> Bridge[NodeBridge]
  Bridge --> Node[Provider P2P node]
  Node --> Ollama[Provider-local Ollama]
  Ollama --> Node --> Bridge --> Gateway --> Web --> Client
```

The gateway has no direct provider-Ollama network route. The node owns the local Ollama connection;
NodeBridge adapts authenticated gateway requests to the node protocol. The future sharded data plane
will let assigned worker stages exchange activations directly over authenticated peer links, not
through the gateway, web frontend or NodeBridge.

## Projects and languages

| Project | Role | Languages (status) |
|---|---|---|
| `P2P-AI-Nodes/` (was Project A) | Supply compute; data plane | C++, Python, Go, Rust, TypeScript (all implemented and tested; distributed runtime in legacy `distributed-ai-model-network/`) |
| `P2P-AI-Gateways/` (was Project B) | Gateway, scheduling, API | Go, Python, Rust, TypeScript (all implemented and tested; Rust has no native TLS) |
| `web/` (currently `p2p-ai-model-network/web/`) | Chat + admin frontend | TypeScript / Next.js only |
| Ollama fork (Project 4) | Virtual GPU adapter | Deferred (ADR-014) |

Folder convention: `<Project>/<Language>/`. Legacy folders `distributed-ai-model-network/` and `p2p-ai-model-network/` are being migrated; see [docs/language-roadmap.md](docs/language-roadmap.md).

## Start here

| I want to... | Read |
|---|---|
| Understand the design | [docs/universal-architecture.md](docs/universal-architecture.md), [docs/architecture.md](docs/architecture.md) |
| Set up a developer workspace / run tests | [scripts/README.md](scripts/README.md) (`scripts/p2p.py` on Windows; `scripts/p2p.sh` on Linux/macOS) |
| Run or build something | [docs/tutorials-quickstart.md](docs/tutorials-quickstart.md), [docs/build-matrix.md](docs/build-matrix.md), [BUILD.md](BUILD.md) |
| Call the API | [docs/protocol-and-api.md](docs/protocol-and-api.md), [docs/network-api.md](docs/network-api.md), [docs/commands.md](docs/commands.md) |
| Know what is done / missing | [docs/REQUIREMENTS_TRACEABILITY.md](docs/REQUIREMENTS_TRACEABILITY.md), [docs/production-readiness.md](docs/production-readiness.md) |
| Security | [docs/security-model.md](docs/security-model.md), [docs/SECURITY.md](docs/SECURITY.md) |
| Plans | [NEXT_TODO.md](NEXT_TODO.md), [docs/gui-roadmap.md](docs/gui-roadmap.md), [docs/latency-roadmap.md](docs/latency-roadmap.md), [docs/language-roadmap.md](docs/language-roadmap.md) |
| Contribute | [CONTRIBUTING.md](CONTRIBUTING.md) |
| Full doc index | [docs/README.md](docs/README.md) |

## Quick start (gateway + local Ollama)

```bash
ollama pull llama3.2:1b
cd P2P-AI-Gateways/Go && go build -o gateway ./cmd/gateway/ && ./gateway
curl http://localhost:8080/api/tags
```
Web frontend: `cd p2p-ai-model-network/web && npm ci && cp .env.example .env && npm run dev` (port 3000). The legacy direct-gateway-to-Ollama compatibility stack is an explicit opt-in: `docker compose -f docker-compose.yml -f docker-compose.direct.yml --profile direct-ollama up -d`. The canonical P2P provider path is `python scripts/p2p.py docker-p2p --model llama3.2:1b`; this proves gateway → NodeBridge → P2P node → provider-local Ollama. Details: [P2P Docker smoke guide](docs/commands/p2p-docker-smoke.md) and [build matrix](docs/build-matrix.md).

## Key architectural decisions

ADR-001 gateway never relays tensors · 002 pipeline parallelism first · 003 backend-neutral runtime · 004 no arbitrary remote execution (typed ops only; nodes never run tools) · 005 models identified by SHA-256 digest · 006 workers enforce policy independently · 007 failure = abort + reschedule · 008 control/data plane split · 009 Linux + NVIDIA first · 010 existing native backend first · 011 language per subsystem · 012 C++ runtime + Go control plane · 013 fail-closed verification · 014 Ollama-compatible facade, fork only after gap analysis. Full text in each project's `docs/DECISIONS.md`.

## Handoff order (AI agents and new contributors)

`AI_INSTRUCTIONS.md` → `CLAUDE.md` → `STATUS.md` → `docs/REQUIREMENTS_TRACEABILITY.md` → `NEXT_TODO.md` → per-project `docs/` (PROJECT_MEMORY, DECISIONS, ROADMAP, TODO) → source and tests.

## License

Licensed under the [Apache License, Version 2.0](LICENSE). Copyright 2026 Johnathan Edward Brown; see [NOTICE](NOTICE) for attribution and third-party notes. Model weights are licensed separately by their publishers.
