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

First physical prototype targets Linux + a GPU (NVIDIA CUDA or AMD ROCm/HIP; Vulkan is the portable path, e.g. AMD on Windows) + two machines + one GPU per machine. The ComputeBackend plan is CPU, CUDA, ROCm/HIP, Vulkan, Metal (`BackendKind`); nothing is vendor-gated. Ollama already supports ROCm/Vulkan.

Reason:
- reduces platform complexity while proving the distributed architecture.

## ADR-010 — Existing Native Inference Backend First

Status: Accepted

Use an established inference backend for GPU math/model execution rather than initially implementing transformer kernels from scratch.

Reason:
- distributed runtime is the project's novel component
- avoids duplicating mature GPU kernel and quantization work

## ADR-011 -- C++ Runtime and Data Plane First
Status: Accepted (supersedes the earlier "Java is the primary control/runtime language" working assumption)
The worker/runtime contract is built in C++20 first; the control plane (Project B) follows once the worker
contract is known. Reason: native GPU ecosystems (CUDA, llama.cpp/GGML, NCCL) are C/C++; avoids JNI/FFM friction.

## ADR-012 -- Two Projects, Per-Subsystem Languages
Status: Accepted
Workspace splits into `distributed-ai-model-network` (this, C++) and `p2p-ai-model-network` (Go gateway/worker,
C++ adapters, TypeScript web, Protobuf protocol). Each folder owns its language and toolchain.

## ADR-013 -- Fail-Closed Verification Until Real Crypto Is Wired
Status: Accepted
`DenyAllVerifier` is the only shipped verifier; no hand-rolled cryptography. Real Ed25519 (vetted library,
FIPS-capable where required) is a TODO. The test-only verifier is labeled INSECURE -- DEV ONLY.
