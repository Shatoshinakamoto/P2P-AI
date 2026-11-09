# Language Support Roadmap

Rule from the design: port each finished project into other languages, only the best-fit ones, each under `<Project>/<Language>/`. The frontend stays TypeScript only.

| Language | Nodes (data plane) | Gateways (control plane) | Why |
|---|---|---|---|
| C++20 | **Primary** (node + distributed runtime) | no | Closest to ggml/llama.cpp and GPU SDKs (CUDA, ROCm/HIP, Vulkan, Metal); lowest overhead for tensors. |
| Go | implemented | **Primary** (implemented) | Strong HTTP/gRPC/concurrency; single static binary; easy to deploy. |
| Rust | implemented | implemented (no native TLS) | Memory safety for code that parses untrusted network input; native speed. |
| Python | implemented | implemented | Biggest AI/ML community; fast contributor on-ramp; GUI prototypes. Not for hot path. |
| TypeScript | implemented | implemented | Shared types with web; easy for web developers and tool-calling SDKs. |
| Java/C#/others | not planned | not planned | Low fit; revisit on demand. |

Scoring (1–5): hot-path performance, GPU ecosystem, network/async, memory safety, contributor pool, packaging.
C++ 5/5/3/2/3/2, Go 3/2/5/4/4/5, Rust 5/3/4/5/3/4, Python 1/5/3/3/5/3, TypeScript 2/1/4/3/5/4 (author judgement, to be revisited).

## Port order

1. Finish Nodes/C++ and Gateways/Go to production (reference implementations; define conformance tests).
2. Shared **conformance suite**: golden frames, signed plans, API request/response fixtures all languages must pass.
   Built 2026-11-08: node golden frames in `P2P-AI-Nodes/spec/vectors.json` (all five nodes), the shared Go/C++
   signed-plan vector ([features/gateway-plan-signing.md](features/gateway-plan-signing.md)), and gateway API fixtures
   in `P2P-AI-Gateways/conformance/` that all four gateways pass ([features/gateway-conformance.md](features/gateway-conformance.md)).
3. Gateways Python (make it actually serve HTTP) and TypeScript; Nodes Python (real inference via llama.cpp bindings).
4. Rust for both.
5. Nodes Go (control-plane-only helper) and Nodes TypeScript last.

Per-language build info: [build-matrix.md](build-matrix.md). Status: [REQUIREMENTS_TRACEABILITY.md](REQUIREMENTS_TRACEABILITY.md) section 6.
