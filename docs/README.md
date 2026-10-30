# P2P Network GPU — Documentation Index

This is the central index for all project documentation.

## Getting Started

| Document | Description |
|----------|-------------|
| `README.md` | Workspace overview and project structure |
| `BUILD.md` | Build, test, and run instructions |
| `CONTRIBUTING.md` | Contributing guide for open source developers |
| `docs/tutorials.md` | Step-by-step tutorials (gateway, runtime, adapters, channel) |
| `docs/network-api.md` | Quick reference for all network API calls |
| `docs/api-reference.md` | Detailed API reference (client, control plane, data plane) |
| `docs/commands.md` | CLI command reference (gateway, worker, client) |
| `CONTRIBUTING.md` | How to contribute code, docs, and improvements |

## Project Documentation

### Project A — `distributed-ai-model-network` (C++20 Runtime)

| Document | Location | Description |
|----------|----------|-------------|
| PROJECT_MEMORY | `distributed-ai-model-network/docs/PROJECT_MEMORY.md` | Durable facts and status |
| DECISIONS | `distributed-ai-model-network/docs/DECISIONS.md` | ADR-001 through ADR-013 |
| ROADMAP | `distributed-ai-model-network/docs/ROADMAP.md` | M0 through M8 milestones |
| TODO | `distributed-ai-model-network/docs/TODO.md` | Implementation progress |
| CHANGELOG | `distributed-ai-model-network/docs/CHANGELOG.md` | Version history |
| SECURITY-LOG | `distributed-ai-model-network/docs/SECURITY-LOG.md` | Security patches and risks |
| TEST_RESULTS | `distributed-ai-model-network/docs/TEST_RESULTS.md` | Test results |
| Protocol v0.1 | `distributed-ai-model-network/protocol/protocol-v0.1.md` | Data-plane protocol spec |
| Feature: Execution Plan Authorization | `distributed-ai-model-network/docs/features/execution-plan-authorization.md` | Plan signing and worker authorization |
| Feature: Framing and Replay | `distributed-ai-model-network/docs/features/framing-and-replay.md` | Frame format and replay protection |
| Feature: TCP Data Channel | `distributed-ai-model-network/docs/features/tcp-data-channel.md` | Worker-to-worker activation transfer |
| Feature: Cluster Architecture | `docs/features/cluster-architecture.md` | 3-way tiers + 4th apex cluster design |
| Feature: Compression | `docs/features/compression.md` | Eco-friendly bandwidth reduction |
| Feature: Latency Optimization | `docs/features/latency-optimization.md` | Simple latency improvements |

### Project B — `p2p-ai-model-network` (Go Control Plane)

| Document | Location | Description |
|----------|----------|-------------|
| PROJECT_MEMORY | `p2p-ai-model-network/docs/PROJECT_MEMORY.md` | Durable facts and status |
| DECISIONS | `p2p-ai-model-network/docs/DECISIONS.md` | ADR-001 through ADR-014 |
| ROADMAP | `p2p-ai-model-network/docs/ROADMAP.md` | M0 through M8 milestones |
| TODO | `p2p-ai-model-network/docs/TODO.md` | Implementation progress |
| CHANGELOG | `p2p-ai-model-network/docs/CHANGELOG.md` | Version history |
| Control Proto | `p2p-ai-model-network/protocol/proto/p2p/v1/control.proto` | Control plane Protobuf schema |
| Feature: Ollama Integration | `p2p-ai-model-network/docs/features/ollama-integration.md` | Ollama-compatible API facade |

### Web Frontend — `web/` (Next.js 16)

| Document | Location | Description |
|----------|----------|-------------|
| Web Frontend README | `web/README.md` | Build, test, run the Next.js frontend |
| Web Architecture | `docs/architecture.md` | Full architecture with diagrams (includes frontend) |


## Shared Standards

| Document | Location | Description |
|----------|----------|-------------|
| AI Instructions | `AI_INSTRUCTIONS.md` | Engineering rules and role |
| Secure Development | `CLAUDE.md` | Security-focused development standards |
| Status & Handoff | `STATUS.md` | Current status and handoff log |

## Security

| Document | Location | Description |
|----------|----------|-------------|
| Security Policy | `docs/SECURITY.md` | Vulnerability reporting and security policy |

## Architecture

| Document | Location | Description |
|----------|----------|-------------|
| Architecture Proposal | `p2p-ai-model-network/docs/ARCHITECTURE-PROPOSAL.md` | (from archive) Full architecture proposal |

## How to Contribute

1. Read `CONTRIBUTING.md`
2. Read `CLAUDE.md` for security standards
3. Read `AI_INSTRUCTIONS.md` for engineering rules
4. Pick an item from `TODO.md`
5. Submit a pull request

## Handoff Order

For AI agents or new contributors continuing work:

1. `AI_INSTRUCTIONS.md`
2. `PROJECT_MEMORY.md` (both projects)
3. `DECISIONS.md` (both projects)
4. `ROADMAP.md` (both projects)
5. `TODO.md` (both projects)
6. `STATUS.md`
7. Relevant protocol/runtime source and tests
