# P2P Network GPU — Architecture Decisions

## ADR-001 — Gateway Is Control Plane Only

Status: Accepted

The gateway coordinates peers, scheduling, model placement, sessions, and policy. It must not relay tensor/activation payloads during normal distributed execution.

Reason:
- avoids gateway bandwidth bottleneck
- improves scalability
- separates trust/control from high-volume data
- permits direct worker-to-worker transport

## ADR-002 — Pipeline Parallelism First

Status: Accepted

The first true distributed execution mode is pipeline parallelism.

Reason:
- lower communication frequency than tensor parallelism
- easier to implement
- better fit for ordinary LANs
- provides a concrete proof that one model can span multiple machines

Tensor parallelism remains a planned capability.

## ADR-003 — Backend-Neutral Runtime

Status: Accepted

Protocol and runtime abstractions must not depend on Ollama or llama.cpp.

Initial backend may be llama.cpp/GGML.

Reason:
- allows CUDA, ROCm, CPU, and future accelerators
- prevents protocol lock-in
- keeps project differentiator focused on distributed execution

## ADR-004 — No Arbitrary Remote Execution

Status: Accepted

Workers expose typed operations such as model loading, tensor allocation, graph execution, transfer, cancellation, and health reporting. They do not expose shell or arbitrary command execution.

Reason:
- limits attack surface
- protects contributor machines
- makes authorization enforceable

## ADR-005 — Model Identity Uses Cryptographic Digest

Status: Accepted

Human-readable model names are metadata. Cryptographic digests are integrity identifiers.

Reason:
- prevents silent model substitution
- enables content-addressed caching
- supports reproducible execution plans

## ADR-006 — Worker Enforces Local Policy

Status: Accepted

A gateway instruction is not sufficient authorization. The worker independently validates identity, signed plan, model digest, device assignment, session authorization, and local resource policy.

Reason:
- prevents a compromised gateway from becoming unrestricted root authority over every worker.

## ADR-007 — Initial Failure Recovery Is Abort + Reschedule

Status: Accepted

The first runtime does not attempt transparent mid-generation worker replacement. A failed session is safely terminated and may be rescheduled.

Reason:
- substantially simpler correctness model
- checkpointed distributed KV recovery is deferred until the basic runtime is proven.

## ADR-008 — Control/Data Plane Separation

Status: Accepted

Control messages and tensor/activation data use logically separate channels and responsibilities.

Reason:
- protects tensor throughput from control traffic
- simplifies observability
- enables future high-performance transports

## ADR-009 — Initial Hardware Target

Status: Accepted

First physical prototype targets Linux + NVIDIA CUDA + two machines + one GPU per machine.

Reason:
- reduces platform complexity while proving the distributed architecture.

## ADR-010 — Existing Native Inference Backend First

Status: Accepted

Use an established inference backend for GPU math/model execution rather than initially implementing transformer kernels from scratch.

Reason:
- distributed runtime is the project's novel component
- avoids duplicating mature GPU kernel and quantization work

## ADR-011 -- Languages Chosen Per Subsystem
Status: Accepted (supersedes "Java is the primary control/runtime language")
Protobuf protocol; Go for gateway, worker, CLI, Ollama integration; C++ for native inference adapters and the
future runtime; TypeScript+React for web; Python only for tooling/benchmarks. Reason: Ollama is Go + native C/C++;
GPU ecosystems are native; clean Go<->C++ boundary preferred over JNI/FFM. Rust only if later justified by tests.

## ADR-012 -- Two Projects
Status: Accepted
`p2p-ai-model-network` (this) and `distributed-ai-model-network` (C++ runtime). The execution-plan schema is
owned by Project A; Project B's control protocol must carry it once the plan wire format is stabilized.

## ADR-013 -- Build Request/Model Distribution Before Distributed Model Execution
Status: Accepted
Network is useful even if cross-machine tensor execution never becomes practical (PDF section 27).

## ADR-014 -- Public API Is Ollama-Compatible; Do Not Fork Ollama Initially
Status: Accepted
Wrap/integrate first; consider a fork only after the protocol stabilizes.
