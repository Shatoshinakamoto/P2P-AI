# Universal Architecture

One picture of the whole system, valid for every implementation language. Names: **P2P-AI-Nodes** (compute suppliers), **P2P-AI-Gateways** (coordinator), **web** (frontend). Older detail: [architecture.md](architecture.md).

```mermaid
flowchart LR
  U[User / app / agent] -->|HTTPS Ollama or OpenAI-style API| G[P2P-AI-Gateways]
  W[web frontend] --> G
  G -->|control: signed plans, mTLS| T1[Tier 1 standard cluster]
  G --> T2[Tier 2 aggregator cluster]
  G --> T3[Tier 3 apex-prep cluster]
  G --> T4[4th: distributed-model cluster]
  T1 -->|compressed partial results| T2 --> T3 --> A[Apex cluster >= 64 GB VRAM]
  T4 <-->|direct activation channel, mTLS| T4
  N[P2P-AI-Nodes software] --- T1
```

## The three tiers plus the fourth cluster

1. **Climb:** lower-tier clusters (small GPUs/CPUs) each answer a share of the request. Their results are compressed and passed up. A higher tier re-checks them against the **original prompt** (drift check) and refines them. The apex cluster (min VRAM configurable, default 64 GB) writes the final answer.
2. **Fourth cluster:** many nodes jointly run **one** large model, split by layers (pipeline parallelism, ADR-002). Activations flow node to node directly; the gateway never relays tensors (ADR-001). This enables models and contexts bigger than any single GPU.
3. **CPU nodes** join a CPU-offload cluster (`GATEWAY_ENABLE_CPU_OFFLOAD_CLUSTER`).
4. **Rule:** at most 2 models loaded per node (`GATEWAY_STRICT_MAX_MODELS_PER_PEER`).

## Planes

| Plane | Carries | Transport | Owner |
|---|---|---|---|
| Client | prompts, streamed tokens, tool calls | HTTPS JSON/SSE | Gateways |
| Control | enrol, heartbeat, signed execution plans, model load | gRPC/Protobuf over mTLS (planned; `control.proto`) | Gateways + Nodes |
| Data | activations/KV frames | framed binary TCP + mTLS | Nodes |

## The four original projects

| # | Project | Where | Status |
|---|---|---|---|
| 1 | Supplier daemon | Nodes | partial |
| 2 | Gateway peer | Gateways | partial |
| 3 | Public API + frontend | Gateways + web | partial |
| 4 | Ollama fork (virtual GPU) | none | deferred (ADR-014) |

## Repository layout

`P2P-AI-Nodes/<Lang>/` and `P2P-AI-Gateways/<Lang>/` hold one implementation per language; `web/` is TypeScript only. Legacy `distributed-ai-model-network/` and `p2p-ai-model-network/` hold code not yet migrated. Status per requirement: [REQUIREMENTS_TRACEABILITY.md](REQUIREMENTS_TRACEABILITY.md).
