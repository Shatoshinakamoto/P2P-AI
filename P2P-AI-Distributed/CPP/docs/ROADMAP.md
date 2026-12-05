# P2P Network GPU — Roadmap

> **2026-12-02 Reconciliation Status (Truth Rule):** Active gateway, desktop, accounts, and federation deliverables moved to the Go-only gateway (`ADR-031`), Go-only active node (`ADR-034`), `P2P-AI-Desktop` (`ADR-025`), `p2p-accounts`, and Federation Hub (`ADR-024`, `ADR-032`, `ADR-037`, `ADR-038`, `ADR-039`). Per-milestone status as of `2026-12-02`:
>
> | Milestone | Status (2026-12-02) | Evidence / Disposition |
> |---|---|---|
> | **M0 — Foundation** | `[x]` **Done** | Protocol, schema, security model, versioning, and architecture docs shipped and verified (`HistoryTest/runs/2026-12-01_082827Z_protocol_ec1fbbb`). |
> | **M1 — Two-Worker Pipeline** | `[~]` **Partial — Single-Host 2-GPU Vulkan Verified; Two-Machine LAN S2 Open** | Real 2-GPU Vulkan pipeline runs archived `2026-11-23` (`HistoryTest/runs/2026-11-23_110642Z_sharded_c685296`, Windows C++ mTLS `378/378` + `Qwen2.5-32B` 46:18 & `qwen3-coder:30b` MoE 36:12); two-machine LAN S2 remains honestly open (`docs/MASTER-TODO.md` §10). |
> | **M2 — Practical Multi-GPU Pipeline** | `[ ]` **Planned / Open** | 3+ heterogeneous stage scheduler and failure recovery remain open. |
> | **M3 — Tensor Parallelism** | `[ ]` **Planned / Open** | Intra-layer distributed collectives (`all-reduce`/`all-gather`) remain open (deferred until pipeline parallelism is measured across LAN). |
> | **M4 — Hybrid Distributed Runtime** | `[ ]` **Planned / Open** | Pipeline + tensor hybrid runtime remains open. |
> | **M5 — High-Performance Transport** | `[ ]` **Planned / Open** | QUIC/RDMA/GPU-direct and adaptive compression remain open. |
> | **M6 — Reliability** | `[ ]` **Planned / Open** | Stage checkpoints, KV recovery, and session migration remain open. |
> | **M7 — Network Product** | `[x]` **Superseded as separate C++ deliverable** | Implemented in Go Gateway (`P2P-AI-Gateways/Go`, `2026-12-02_204138Z_gateway_38466eb` 5/5 packages PASS), `P2P-AI-Desktop`, CLI, SDK, model registry, and observability per `ADR-025` / `ADR-031` / `ADR-034`. |
> | **M8 — Public Network** | `[x]` **Superseded as separate C++ deliverable** | Implemented via `p2p-accounts`, Federation Hub (`ADR-024`), Master Gateway & `P2P-AI-Stuns` (`ADR-032` / `ADR-037`), NEXUS parity gate (`ADR-038`), and Multi-Upstream Dev-Orchestrators (`ADR-039`). |

## M0 — Foundation (`[x]` Done)

Goal: establish a stable protocol and repository conventions.

Deliverables:
- protocol specification
- schema definitions
- security model
- architecture documentation
- compatibility/versioning rules

## M1 — Two-Worker Pipeline (`[~]` Single-Host 2-GPU Vulkan Verified 2026-11-23; Two-Machine LAN S2 Open)

Goal: one model executes across two physical GPUs.

Topology:

GPU A -> activation -> GPU B

Deliverables:
- authenticated workers
- execution plan
- model partition
- persistent data channel
- activation transfer
- distributed session
- token streaming

## M2 — Practical Multi-GPU Pipeline (`[ ]` Planned / Open)

Goal: support 3+ devices and heterogeneous GPUs.

Deliverables:
- topology-aware placement
- performance-aware partitioning
- model affinity
- resource-aware scheduling
- queue management
- basic failure recovery

## M3 — Tensor Parallelism (`[ ]` Planned / Open)

Goal: multiple GPUs cooperate inside model layers.

Deliverables:
- distributed tensors
- collectives
- all-reduce
- all-gather
- reduce-scatter
- synchronization
- topology-aware collective planning

## M4 — Hybrid Distributed Runtime (`[ ]` Planned / Open)

Goal:

pipeline parallelism + tensor parallelism

Deliverables:
- hierarchical device groups
- stage-local tensor groups
- optimized collective routing
- heterogeneous topology planning

## M5 — High-Performance Transport (`[ ]` Planned / Open)

Goal: reduce distributed execution overhead.

Deliverables:
- QUIC/TCP baseline
- RDMA
- GPU-direct where feasible
- zero/low-copy paths
- adaptive compression
- transport benchmarking

## M6 — Reliability (`[ ]` Planned / Open)

Goal: tolerate worker failures.

Deliverables:
- execution checkpoints
- KV-state recovery
- stage replacement
- session migration
- deterministic restart semantics

## M7 — Network Product (`[x]` Superseded as C++ Deliverable — Shipped in Go Gateway & `P2P-AI-Desktop` per ADR-025/ADR-031)

Goal: usable open-source P2P network.

Deliverables:
- Ollama-compatible API
- CLI
- SDK
- React administration UI
- peer contribution policies
- model registry
- observability

## M8 — Public Network (`[x]` Superseded as C++ Deliverable — Shipped in `p2p-accounts` & Federation Hub per ADR-024/ADR-032/ADR-037/ADR-038/ADR-039)

Goal: safely support peers operated by unrelated parties.

Deliverables:
- trust domains
- privacy policy enforcement
- workload confidentiality options
- stronger attestation where available
- reputation/health mechanisms
- quotas/resource accounting

## Non-Goals for Early Milestones

- arbitrary remote code execution
- transparent Internet-wide tensor parallelism without benchmarks
- custom GPU kernels before backend reuse is insufficient
- centralized gateway relaying tensor data
- treating total network VRAM as one globally addressable memory pool
