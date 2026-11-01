# Production Readiness Checklist

Passing library tests is not the same as a deployable public service. Current state: **not production ready**, but now **built, tested and run end-to-end on one Windows host** (2026-11-01).

## Evidence (integration validation)

- Builds/tests pass for all 4 gateways, all 5 nodes, the C++ runtime (CMake, ctest 4/4), web (11 tests, `next build`) and the worker — see [STATUS.md](../STATUS.md).
- Real e2e: 20/20 gateway × node combinations pass against local Ollama (`granite4:3b`) through [NodeBridge](../P2P-AI-Gateways/NodeBridge/README.md): auth, OpenAI/Ollama APIs, streaming, client-executed tool calls, usage caps, rate limits.
- **Known blockers:** legacy gateway does not compile; mTLS unverified (no OpenSSL for MinGW); Rust gateway and C++ node lack native TLS; no llama.cpp GPU backend (NVIDIA CUDA / AMD ROCm/HIP / Vulkan / Metal; Ollama only); Docker unavailable/unverified; AMD detection verified by mocks only; true sharded inference not bridged; no load/soak testing; no GitHub CI run yet.

| Area | Required before public launch | State |
|---|---|---|
| Build | All components compile in CI on clean machines | ⬜ never compiled |
| Tests | Unit, integration (`test_integration.py`), 2-machine distributed test | 🟡 unit tests exist |
| AuthN/Z | Password hashing (Argon2id), signed sessions, API keys, real role model | ⬜ see [security-model.md](security-model.md) |
| Limits | Fail-closed rate limit, caps, per-IP flood control in the gateway | 🟡 |
| Transport | TLS on gateway, mTLS control plane, TLS pin verification | ⬜ |
| Enrolment | HELLO/CHALLENGE/REGISTER + version negotiation | ⬜ |
| Inference | Real backend (llama.cpp with CUDA/ROCm/Vulkan/Metal) behind the stage runner; real peer registry | ⬜ stub |
| API | OpenAI-compatible + tool-call surface; full Ollama subset | ⬜ |
| Ops | Metrics, tracing, structured logs, health, backups | ⬜ |
| Supply chain | SBOM, pinned deps, vulnerability scans, LICENSE | ⬜ |
| Docs | Tutorials, API, build, security | ✅ this docs set |

Full prioritized plan: [../NEXT_TODO.md](../NEXT_TODO.md).
