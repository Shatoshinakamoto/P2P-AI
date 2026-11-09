# P2P-AI-Distributed/CPP (was distributed-ai-model-network) -- Memory
Goal: one model executes across 2+ physical GPUs (pipeline parallelism first), activations direct worker<->worker.
Siblings: `../../P2P-AI-Gateways` and `../../P2P-AI-Nodes` (gateway and node network, Ollama-compatible API) and `../../P2P-AI-Web` (web UI).
Language decision (supersedes earlier "Java primary"): **C++20 runtime/data plane** first; control-plane
languages are chosen per subsystem in Project B (Go gateway/worker, TypeScript web, Protobuf protocol).
Hard rules: gateway not in tensor path; worker enforces policy; model identity = digest; aggregate VRAM != one pool;
no arbitrary remote execution; measure before claiming WAN viability.
Status (v0.1.0): planner, framing, plan authorization, session state machine, CPU reference backend,
in-process 2-stage pipeline -- all unit-tested. Native backend layer: GGUF parser (gguf.hpp/gguf.cpp)
+ llama.cpp adapter (llama_adapter.hpp/llama_adapter.cpp) written. TCP data channel:
tcp_channel.hpp/cpp (Transport abstraction, credit-flow-controlled Channel), mtls_transport.hpp/cpp
(OpenSSL TLS 1.3 mTLS, production-ready). Cluster-aware planning: cluster_planner.hpp/cpp (3-way tiers
+ apex cluster ≥64-96GB). Compression layer: compression.hpp/cpp (zstd/lz4/no-compression, bomb protection).
Prompt verifier: prompt_verifier.hpp/cpp (original prompt vs cluster response drift check).
Ed25519 signatures: ed25519_verifier.hpp/cpp (libsodium-backed plan verification, fail-closed).
NOT yet compiled. NOT done: sockets compilation/testing, GPU backends (CUDA/ROCm/Vulkan/Metal), real model execution, benchmarks.
Threat model doc: docs/THREAT-MODEL.md. First real target: Linux + GPU (CUDA or ROCm/HIP), 2 machines, 1 GPU each.
