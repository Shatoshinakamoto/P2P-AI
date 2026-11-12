# P2P-AI-Distributed (sharded inference)

> Part of [P2P-AI](../README.md). **Try it:** [tutorial part 11.3](../tutorial.md#113-run-the-sharded-runtimes-tests) · **Docker:** [sharded test](../dockers.md#12-test-layouts) · **Wire format:** [protocol-v0.1](CPP/protocol/protocol-v0.1.md) (no HTTP API)

Splits one model across several machines: a head node runs the first layers of a pinned GGUF file and a stage worker
runs the rest, with activations sent node to node over mutually authenticated TLS 1.3. The gateway only signs the
execution plan ([docs/features/gateway-plan-signing.md](../docs/features/gateway-plan-signing.md)); it never carries
tensors. Milestones are in [`CPP/docs/ROADMAP.md`](CPP/docs/ROADMAP.md), the threat model in
[`CPP/docs/THREAT-MODEL.md`](CPP/docs/THREAT-MODEL.md).

The runtime is C++20 only, close to llama.cpp/GGML and the GPU SDKs ([docs/language-roadmap.md](../docs/language-roadmap.md)):

| Dir | Stack | Run tests |
|---|---|---|
| [`CPP/`](CPP/README.md) | C++20, CMake + Ninja, OpenSSL (mTLS), libsodium, zstd, lz4, optional llama.cpp | `cmake -S CPP -B build -G Ninja && cmake --build build && ctest --test-dir build --output-on-failure` |

The binaries are `p2p_stage_worker` ([docs/commands/p2p-stage-worker.md](../docs/commands/p2p-stage-worker.md)) and
`p2p_stage_head` ([docs/commands/p2p-stage-head.md](../docs/commands/p2p-stage-head.md)). The two-container Docker
test is `python scripts/p2p.py docker-sharded` ([docs/commands/p2p-docker-sharded.md](../docs/commands/p2p-docker-sharded.md)).

Moved here from `distributed-ai-model-network/` on 2026-11-08 to follow the `<Project>/<Language>/` folder convention
([docs/MASTER-TODO.md](../docs/MASTER-TODO.md) section 13, REQUIREMENTS R-063). The code did not change with the move;
git history follows the files (`git log --follow`). The protocol spec (`CPP/protocol/`) and the project docs
(`CPP/docs/`) stay next to the code for now, because only one language implements them.
