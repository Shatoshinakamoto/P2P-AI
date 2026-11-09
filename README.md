# P2P-AI — Distributed AI Inference Network

**Pool GPU and CPU power from many computers to run AI models (Ollama-style) through one secure gateway.**

> **Status: early development, not production ready.** The components build and their tests pass, and the Docker test runs gateway → P2P node → Ollama end to end; the public network, signed releases and the sharded runtime's head driver are still open. See [STATUS.md](STATUS.md), the to-do list in [docs/MASTER-TODO.md](docs/MASTER-TODO.md) and the per-requirement audit in [docs/REQUIREMENTS_TRACEABILITY.md](docs/REQUIREMENTS_TRACEABILITY.md).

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
  Web --> Gateway[P2P-AI Gateway: API 8080, node port 8090]
  Node[Provider P2P node] -->|calls out: enroll, heartbeat, results| Gateway
  Gateway -.->|signed jobs on the heartbeat| Node
  Node --> Ollama[Provider-local Ollama]
```

The gateway has no direct provider-Ollama network route. The node owns the local Ollama connection
and always calls the gateway, never the other way round: it connects to the gateway's node port,
shows the enrollment token, proves its own key, and runs only jobs the gateway signed with its key.
So a node's machine opens no port. The Go gateway does this itself since 2026-11-07; the separate
NodeBridge adapter is kept only for the Python, TypeScript and Rust gateways. A plain-language
walk-through is in [DEPLOYMENT.md](DEPLOYMENT.md#how-a-node-joins-a-gateway-in-plain-words). The
future sharded data plane will let assigned worker stages exchange activations directly over
authenticated peer links, not through the gateway or web frontend.

To offer your own machine's CPU or GPU to someone else's gateway, run only a node and its Ollama,
with one command: `deploy/peer-node/setup.sh` (Windows: `setup.ps1`), see
[docs/commands/peer-node-setup.md](docs/commands/peer-node-setup.md). It uses
[deploy/peer-node/compose.yml](deploy/peer-node/compose.yml), explained in
[docs/configuration/peer-node-compose.md](docs/configuration/peer-node-compose.md). The gateway side for
nodes on other machines is [deploy/gateway/compose.yml](deploy/gateway/compose.yml) (TLS, approval on):
[docs/configuration/gateway-compose.md](docs/configuration/gateway-compose.md).

## Projects and languages

| Project | Role | Languages (status) |
|---|---|---|
| `P2P-AI-Nodes/` (was Project A) | Supply compute; data plane | C++, Python, Go, Rust, TypeScript (all implemented and tested) |
| `P2P-AI-Gateways/` (was Project B) | Gateway, scheduling, API | Go, Python, Rust, TypeScript (all implemented and tested; Rust has no native TLS) |
| `P2P-AI-Distributed/` | Sharded inference: one model split across machines (stage worker, head driver, mTLS, GGUF) | C++20 (`P2P-AI-Distributed/CPP/`, moved from `distributed-ai-model-network/` on 2026-11-08) |
| `P2P-AI-Web/` | Chat + admin frontend | TypeScript / Next.js only (`P2P-AI-Web/TypeScript/`, moved from `p2p-ai-model-network/web/` on 2026-11-08) |
| Ollama fork (Project 4) | Virtual GPU adapter | Deferred (ADR-014) |

Folder convention: `<Project>/<Language>/`. The legacy folder `p2p-ai-model-network/` (control-plane schema, peer agent, database schema) is being migrated; see [docs/language-roadmap.md](docs/language-roadmap.md).

## Start here

| I want to... | Read |
|---|---|
| Understand the design | [docs/universal-architecture.md](docs/universal-architecture.md), [docs/architecture.md](docs/architecture.md) |
| Run or build something | [docs/tutorials-quickstart.md](docs/tutorials-quickstart.md), [docs/build-matrix.md](docs/build-matrix.md), [BUILD.md](BUILD.md) |
| Call the API | [docs/protocol-and-api.md](docs/protocol-and-api.md), [docs/network-api.md](docs/network-api.md), [docs/commands.md](docs/commands.md) |
| Know what is done / missing | [docs/REQUIREMENTS_TRACEABILITY.md](docs/REQUIREMENTS_TRACEABILITY.md), [docs/production-readiness.md](docs/production-readiness.md) |
| Security | [docs/security-model.md](docs/security-model.md), [docs/SECURITY.md](docs/SECURITY.md) |
| Plans | [docs/MASTER-TODO.md](docs/MASTER-TODO.md) (every open goal), [docs/platform-roadmap.md](docs/platform-roadmap.md) (phases), [NEXT_TODO.md](NEXT_TODO.md), [docs/gui-roadmap.md](docs/gui-roadmap.md), [docs/latency-roadmap.md](docs/latency-roadmap.md), [docs/language-roadmap.md](docs/language-roadmap.md) |
| Contribute | [CONTRIBUTING.md](CONTRIBUTING.md) |
| Full doc index | [docs/README.md](docs/README.md) |

## Quick start (gateway + local Ollama)

```bash
ollama pull llama3.2:1b
cd P2P-AI-Gateways/Go && go build -o gateway ./cmd/gateway/ && ./gateway
curl http://localhost:8080/api/tags
```
Web frontend: `cd P2P-AI-Web/TypeScript && npm ci && cp .env.example .env && npm run dev` (port 3000). The legacy direct-gateway-to-Ollama compatibility stack is an explicit opt-in: `docker compose -f docker-compose.yml -f docker-compose.direct.yml --profile direct-ollama up -d`. The canonical P2P provider path is `python scripts/p2p.py docker-p2p --model llama3.2:1b` (add `--node-lang go`, `rust`, `typescript` or `cpp` for the other nodes); this proves gateway → P2P node → provider-local Ollama. Details: [P2P Docker smoke guide](docs/commands/p2p-docker-smoke.md) and [build matrix](docs/build-matrix.md).

## Key architectural decisions

ADR-001 gateway never relays tensors · 002 pipeline parallelism first · 003 backend-neutral runtime · 004 no arbitrary remote execution (typed ops only; nodes never run tools) · 005 models identified by SHA-256 digest · 006 workers enforce policy independently · 007 failure = abort + reschedule · 008 control/data plane split · 009 Linux + NVIDIA first · 010 existing native backend first · 011 C++ runtime and data plane first · 012 two projects, language per subsystem · 013 fail-closed verification · 014 Ollama-compatible facade, fork only after gap analysis · 015 compression optional, never needed for correctness · 016 request and model distribution before distributed execution. Full text in [docs/DECISIONS.md](docs/DECISIONS.md) (one copy for the whole repository).

## Handoff order (AI agents and new contributors)

`AI_INSTRUCTIONS.md` → `CLAUDE.md` → `STATUS.md` → `docs/REQUIREMENTS_TRACEABILITY.md` → `NEXT_TODO.md` → `docs/MASTER-TODO.md` → `docs/DECISIONS.md` → per-project `docs/` (PROJECT_MEMORY, TODO; the sharded runtime's ROADMAP is in `P2P-AI-Distributed/CPP/docs/`) → source and tests.

## License

Licensed under the [Apache License, Version 2.0](LICENSE). Copyright 2026 Johnathan Edward Brown; see [NOTICE](NOTICE) for attribution and third-party notes. Model weights are licensed separately by their publishers.
