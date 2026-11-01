# Architecture Overview — P2P Network GPU

## Executive Summary

P2P Network GPU is an open-source, secure, distributed AI inference network
with two distinct execution modes:

1. **Distributed single-model inference** (Project A): One model is partitioned
   across multiple physical GPUs using pipeline parallelism. Activations move
   directly worker-to-worker; the gateway never relays tensors.

2. **Federated/ensemble Ollama serving** (Project B): Peers run independent
   local Ollama models; the gateway routes, load-balances, and combines
   responses. More practical as an early demo, but does NOT pool VRAM.

These are separate execution modes and are labeled clearly in the API/UI.

## System Components

```
┌─────────────────────────────────────────────────────────────────────┐
│                      CLIENT (Ollama-Compatible)                     │
│  curl / ollama client / custom SDK  ──HTTP/JSON──>  Gateway:8080   │
└─────────────────────────────────────────────────────────────────────┘
                                      │
                                      ▼
┌─────────────────────────────────────────────────────────────────────┐
│                    PROJECT B — CONTROL PLANE (Go)                    │
│                                                                       │
│  ┌─────────────┐   ┌─────────────┐   ┌─────────────┐                │
│  │ Ollama API  │   │  Scheduler  │   │   Worker    │                │
│  │   Handler   │   │  (affinity, │   │ Policy Gate │                │
│  │  /api/chat  │   │   cap,      │   │ (digest     │                │
│  │  /api/generate│ │   eviction) │   │  allowlist) │                │
│  └─────────────┘   └─────────────┘   └─────────────┘                │
│           │                    │                      │             │
│           └──────────gRPC+mTLS─┴──────────────────────┘             │
│                          Control Plane                              │
│                          (signed plans,                            │
│                           enrollment,                              │
│                           heartbeats)                              │
└─────────────────────────────────────────────────────────────────────┘
                                      │
                                      │ direct data channel
                                      ▼ (worker-to-worker, gateway bypasses)
┌─────────────────────────────────────────────────────────────────────┐
│                 PROJECT A — DATA PLANE (C++20)                       │
│                                                                       │
│  Worker A                                              Worker B      │
│  ┌──────────┐     activations     ┌──────────┐                  │
│  │ Stage 0  │ ────────────────>  │ Stage 1  │                  │
│  │ layers   │  (framed binary     │ layers   │                  │
│  │ 0..k-1   │   frames, CRC32,    │ k..L-1   │                  │
│  │          │   sequence, credits)│          │                  │
│  └──────────┘                     └──────────┘                  │
│       ▲                              ▲                            │
│       │                              │                            │
│   GGUF parser                   GGUF parser                       │
│   LlamaBackend                  LlamaBackend                      │
│   ComputeBackend                ComputeBackend                    │
└─────────────────────────────────────────────────────────────────────┘
```

## Project A — C++20 Runtime (Data Plane)

**Purpose:** Execute one model across multiple physical GPUs using pipeline
parallelism, with 3-way cluster tiers plus an optional 4th apex cluster.

### Components

| Component | File | Purpose |
|-----------|------|---------|
| Result/Status | `result.hpp` | Explicit error handling (no exceptions) |
| Bytes | `bytes.hpp` | Deterministic big-endian serialization |
| TensorDescriptor | `tensor_descriptor.hpp` | Overflow-checked tensor sizes |
| Activation | `activation.hpp` | Activation tensor wire encoding |
| Framing | `framing.hpp` | 32-byte frame header, CRC32, sequence replay guard |
| ExecutionPlan | `execution_plan.hpp` | Signed plan + worker authorization |
| Signature | `signature.hpp` | Signature verifier interface (fail-closed) |
| ExecutionSession | `execution_session.hpp` | Session state machine |
| ComputeBackend | `compute_backend.hpp` | Backend abstraction (CPU reference; planned GPU: NVIDIA CUDA, AMD ROCm/HIP, Vulkan, Metal) |
| PipelinePlanner | `pipeline_planner.hpp` | Capacity- and latency-aware layer partitioning |
| StageRunner | `stage_runner.hpp` | One pipeline stage: frame → validate → forward → frame |
| GGUF Parser | `gguf.hpp` + `gguf.cpp` | GGUF v3 model file parser |
| Llama Adapter | `llama_adapter.hpp` + `llama_adapter.cpp` | llama.cpp/GGML backend adapter |
| TCP Channel | `tcp_channel.hpp` + `tcp_channel.cpp` | Worker-to-worker data channel |
| Cluster Planner | `cluster_planner.hpp` + `cluster_planner.cpp` | 3-way tiers + apex cluster planning |
| Compression | `compression.hpp` + `compression.cpp` | zstd/lz4/toon compression layer |
| Prompt Verifier | `prompt_verifier.hpp` + `prompt_verifier.cpp` | Original prompt vs response drift check |

### Cluster-Aware Pipeline (3-Way + Apex)

Requests climb from lower clusters to higher clusters:

```
Tier 1 (Standard GPU/CPU, 8-32GB) →
Tier 2 (Aggregator, 32-64GB) →
Tier 3 (Apex Prep, 64-96GB) →
Tier 4 (Apex, ≥64-96GB configurable)
```

Each tier processes its assigned layers and passes compressed responses up.
The apex cluster produces the final thorough response. Cluster count is
configurable (1-8 clusters per request).

### Prompt Rechecking (Ladder Verification)

As responses climb from tier to tier, each tier rechecks its output against
the original prompt using a keyword overlap heuristic. Higher tiers have
stricter consistency thresholds (apex: ≥30% overlap; tier 1: ≥15%).

### Key Design Decisions

- **ADR-001:** Gateway never relays tensor/activation payloads
- **ADR-002:** Pipeline parallelism first (not tensor parallelism)
- **ADR-003:** Backend-neutral; llama.cpp/GGML initial backend
- **ADR-004:** No arbitrary remote execution
- **ADR-005:** Model identity = SHA-256 digest
- **ADR-006:** Worker independently enforces policy
- **ADR-007:** Failure recovery = abort + reschedule
- **ADR-008:** Control/data plane separation
- **ADR-009:** Linux + GPU (NVIDIA CUDA or AMD ROCm/HIP; Vulkan portable), 2 machines, 1 GPU each
- **ADR-010:** Existing native backend first

### Data Flow

```
Client request → Gateway (control plane)
     ↓
Gateway signs ExecutionPlan → Worker A + Worker B
     ↓
Worker A computes layers 0..k-1 → activation frame → Worker B
     ↓
Worker B computes layers k..L-1 → final output → Gateway
     ↓
Gateway streams response to Client
```

## Project B — Go Control Plane (Product Layer)

**Purpose:** Coordinate workers, schedule jobs, expose Ollama-compatible API.

### Components

| Component | File | Purpose |
|-----------|------|---------|
| Ollama Types | `types.go` | Chat/Generate/Tags request/response types |
| Adapter Interface | `adapter.go` | `Adapter` + `MultiAdapter` fallback |
| LocalOllama Adapter | `local.go` | Forwards to local Ollama HTTP instance |
| HTTP Handlers | `handler.go` | `/api/chat`, `/api/generate`, `/api/tags` |
| Gateway Main | `cmd/gateway/main.go` | Gateway server entry point |
| Scheduler | `gateway/internal/scheduler/scheduler.go` | Affinity/cap/eviction placement |
| Worker Policy | `worker/internal/policy/policy.go` | Digest allowlist, model cap, limits |
| Control Proto | `protocol/proto/p2p/v1/control.proto` | gRPC+Protobuf control schema |

### Key Design Decisions

- **ADR-011:** Languages chosen per subsystem (Go for gateway/worker, C++ for adapters, TypeScript for web)
- **ADR-012:** Two projects (C++ runtime + Go control plane)
- **ADR-013:** Fail-closed verification until real crypto wired
- **ADR-014:** Ollama-compatible API facade; fork only as last resort

### Execution Modes

| Mode | Description | Status |
|------|-------------|--------|
| `replica` | Route to single worker serving the model | Implemented |
| `map_reduce` | Shard context across workers; synthesize on apex peer | Accepted, not implemented |
| `pipeline` | Route through Project A's distributed runtime | Accepted, not implemented |

## Trust Profiles

| Profile | Description | Use Case |
|---------|-------------|----------|
| `private` | Peers explicitly controlled by same operator | Sensitive workloads |
| `trusted` | Operator-defined approved group | Disclosed operators, policy |
| `public` | Independently operated peers; user opts in with warning | Public compute |

## Security Boundaries

| Boundary | Protection |
|----------|------------|
| Client → Gateway | TLS 1.3, input validation, size limits |
| Gateway → Worker | mTLS, signed plans, worker-side policy |
| Worker → Worker | Direct TCP, frame validation, credit flow control |
| Worker local | Digest allowlist, model cap, context limits |

## What Is NOT a Safe Assumption

- **Aggregate VRAM is not contiguous VRAM.** A 4 × 24 GB pool ≠ one 96 GB GPU.
- **WAN tensor parallelism is not practical** as a first target.
- **A generic GPU-call interceptor is not realistic.** Use explicit backend stage boundaries.
- **Forking Ollama is a last resort.** Start with the API facade.

## Project Scope (Current v0.1.0)

### Included

- C++20 runtime: framing, activation encoding, execution plan, worker authorization, pipeline planner, session state machine, stage runner, GGUF parser, llama adapter, TCP channel
- Go control plane: Ollama-compatible API, scheduler, worker policy, control proto schema
- 66-check C++ test suite (passing)
- Build instructions, API reference, network API docs, tutorials, contributing guide

### Not Included (TODO)

- mTLS/AEAD transport (PlainTcpTransport is DEV ONLY)
- Real Ed25519 signatures (DenyAllVerifier is fail-closed)
- GPU ComputeBackends: CUDA (NVIDIA), ROCm/HIP (AMD), Vulkan (portable, AMD on Windows), Metal (Apple)
- Real model execution (llama.cpp with the above backends; Ollama already supports ROCm/Vulkan today)
- Worker registry, peer auth, heartbeat/topology
- map_reduce/pipeline orchestration across workers
- React admin UI, CLI, SDKs
- Go code compilation (no toolchain in authoring sandbox)

## Non-Goals (Early Milestones)

- Arbitrary remote code execution
- Transparent Internet-wide tensor parallelism without benchmarks
- Custom GPU kernels before backend reuse is insufficient
- Centralized gateway relaying tensor data
- Treating total network VRAM as one globally addressable memory pool
