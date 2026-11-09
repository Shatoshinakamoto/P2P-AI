# P2P-AI-Distributed/CPP: the C++20 sharded-inference runtime

Distributed GPU runtime: one model partitioned across physical GPUs with pipeline parallelism, activations
moving worker-to-worker (the gateway never relays tensors). Language: **C++20** (compute/data plane).

```
protocol/   data-plane protocol spec v0.1
runtime/    header-only C++20 library + smoke demo + tests
docs/       memory, decisions, roadmap, TODO, changelog, security log, test results, feature docs
```
Build/test: `make test smoke` (g++ >= 12; no external dependencies). Version: see `docs/CHANGELOG.md`.
Read order for new contributors/AI: `../../AI_INSTRUCTIONS.md`, `docs/PROJECT_MEMORY.md`, `../../docs/DECISIONS.md`
(one copy for the whole repository since 2026-11-08), `docs/ROADMAP.md`, `docs/TODO.md`.

## Compute backends
Only the CPU path executes operations through the stage-based `ComputeBackend`. Vulkan/CUDA/HIP are optional, build-guarded, detection-only there (mock-tested selection). Separately, `GgufInferenceEngine` runs **real GGUF completions via llama.cpp** when built with `-DP2PGPU_WITH_LLAMA=ON`: CPU is verified with a real model; CUDA/HIP/Vulkan/Metal are wired to llama.cpp's own backends with fail-closed checks but **untested on hardware** here. See [BUILD.md](BUILD.md#compute-backend-capability-matrix) and [docs/features/gguf-inference.md](docs/features/gguf-inference.md).

