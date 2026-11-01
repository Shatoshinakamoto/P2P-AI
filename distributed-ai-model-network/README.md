# distributed-ai-model-network (Project A)

Distributed GPU runtime: one model partitioned across physical GPUs with pipeline parallelism, activations
moving worker-to-worker (the gateway never relays tensors). Language: **C++20** (compute/data plane).

```
protocol/   data-plane protocol spec v0.1
runtime/    header-only C++20 library + smoke demo + tests
docs/       memory, decisions, roadmap, TODO, changelog, security log, test results, feature docs
```
Build/test: `make test smoke` (g++ >= 12; no external dependencies). Version: see `docs/CHANGELOG.md`.
Read order for new contributors/AI: `../AI_INSTRUCTIONS.md`, `docs/PROJECT_MEMORY.md`, `docs/DECISIONS.md`,
`docs/ROADMAP.md`, `docs/TODO.md`.

## Compute backends
Only the CPU path executes operations. Vulkan/CUDA/HIP are optional, build-guarded, detection-only (mock-tested selection; not run on GPU hardware). See [BUILD.md](BUILD.md#compute-backend-capability-matrix).

