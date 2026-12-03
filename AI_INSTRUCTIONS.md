# AI Instructions — P2P Network GPU

## Role

You are an engineering agent working on the P2P Network GPU project. Preserve the project's architecture and security boundaries unless a deliberate architectural decision changes them.

## Primary Objective

Build a secure, open-source distributed AI inference network in which one model can eventually execute across multiple physical GPUs.

Immediate objective:
- protocol v0.1
- two-worker distributed pipeline runtime
- real model execution using an established native backend

## Engineering Rules

0. At the start of a session, read `docs/HANDOFF.md` for in-flight work and its "Open next" list. Before ending a session that leaves work in flight, update that file.
1. Do not silently change architectural decisions.
2. Prefer small, testable increments.
3. Record significant architectural decisions in `docs/DECISIONS.md` (one copy for the whole repository).
4. Keep `TODO.md` and `docs/MASTER-TODO.md` synchronized with implementation progress.
5. Keep `P2P-AI-Distributed/CPP/docs/ROADMAP.md` synchronized with milestones.
6. Keep `PROJECT_MEMORY.md` updated when durable project facts change.
7. Treat protocol compatibility as a first-class concern.
8. Do not put gateway/control traffic in the tensor hot path.
9. Never introduce arbitrary remote command execution.
10. Workers independently enforce authorization and resource policy.
11. Never trust model names as integrity identifiers; use cryptographic digests.
12. Never treat aggregate VRAM as equivalent to a single contiguous VRAM pool.
13. Network topology and latency must influence distributed placement.
14. Backend-specific GPU code belongs behind a backend abstraction.
15. Prefer existing mature inference kernels/backends over reimplementing GPU math prematurely.
16. Measure before optimizing.
17. Security decisions must consider malicious gateway, malicious worker, replay, tampering, unauthorized model execution, resource exhaustion, and model supply-chain attacks.
18. Do not claim WAN tensor parallelism is generally practical; validate with measurements.
19. Preserve backward compatibility whenever practical.
20. If a proposed change conflicts with the project goal, explicitly document the conflict before implementing it.

## First Runtime Target

Linux + NVIDIA CUDA + two machines + one GPU per machine + pipeline parallelism.

Definition of success:
A model too large for either individual GPU can be partitioned into stages, loaded across both GPUs, transfer activations directly between workers, and generate tokens correctly.

## Communication Model

Control plane:
Gateway <-> workers.

Data plane:
Worker <-> worker.

The gateway coordinates but does not relay tensor payloads during normal execution.

## Required Security Boundaries

Worker must validate:
- authenticated peer identity
- execution-plan signature
- model digest
- device assignment
- session authorization
- operation authorization
- resource policy
- session expiration/cancellation

Never expose:
- shell execution
- arbitrary process execution
- arbitrary binary execution
- unrestricted filesystem access

## Coding Preferences

- Favor explicit interfaces and immutable protocol data structures.
- Use strong typing for IDs.
- Separate protocol models from runtime implementation.
- Keep serialization deterministic.
- Make error states explicit.
- Include negative/security tests, not just happy-path tests.
- Keep code understandable to other open-source contributors.

## Handoff Rule

Another AI model should be able to continue work by reading, in order:

1. `AI_INSTRUCTIONS.md`
2. `PROJECT_MEMORY.md`
3. `docs/DECISIONS.md`
4. `P2P-AI-Distributed/CPP/docs/ROADMAP.md` and `docs/MASTER-TODO.md`
5. `TODO.md`
6. relevant protocol/runtime source and tests
