# P2P Network GPU — Roadmap

## M0 — Foundation

Goal: establish a stable protocol and repository conventions.

Deliverables:
- protocol specification
- schema definitions
- security model
- architecture documentation
- compatibility/versioning rules

## M1 — Two-Worker Pipeline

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

## M2 — Practical Multi-GPU Pipeline

Goal: support 3+ devices and heterogeneous GPUs.

Deliverables:
- topology-aware placement
- performance-aware partitioning
- model affinity
- resource-aware scheduling
- queue management
- basic failure recovery

## M3 — Tensor Parallelism

Goal: multiple GPUs cooperate inside model layers.

Deliverables:
- distributed tensors
- collectives
- all-reduce
- all-gather
- reduce-scatter
- synchronization
- topology-aware collective planning

## M4 — Hybrid Distributed Runtime

Goal:

pipeline parallelism + tensor parallelism

Deliverables:
- hierarchical device groups
- stage-local tensor groups
- optimized collective routing
- heterogeneous topology planning

## M5 — High-Performance Transport

Goal: reduce distributed execution overhead.

Deliverables:
- QUIC/TCP baseline
- RDMA
- GPU-direct where feasible
- zero/low-copy paths
- adaptive compression
- transport benchmarking

## M6 — Reliability

Goal: tolerate worker failures.

Deliverables:
- execution checkpoints
- KV-state recovery
- stage replacement
- session migration
- deterministic restart semantics

## M7 — Network Product

Goal: usable open-source P2P network.

Deliverables:
- Ollama-compatible API
- CLI
- SDK
- React administration UI
- peer contribution policies
- model registry
- observability

## M8 — Public Network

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
