# Production Readiness Checklist

Passing tests on one machine is not the same as a deployable public service. Current state: **not production ready**. Code is built, tested and run end-to-end on one Windows host (audit pass 3, 2026-11-01, `main` @ `4afc793`). No GitHub CI run, Linux run, Docker run or multi-machine run is recorded.

## Evidence

- Unit/integration tests: all 4 gateways (Py 25+1 skip, TS 18, Go 17 race-clean, Rust 16), all 5 nodes, C++ runtime (CMake ctest 4/4), web (11 vitest + `next build`), worker. Commands and results: [STATUS.md](../STATUS.md); reproduce with `scripts\test-all.ps1`.
- Live e2e against local Ollama (`granite4:3b`): `scripts\e2e-matrix.ps1` 20/20 gateway × node combinations; `scripts\e2e-tiers.ps1 -Gateways python,go -Web` 14/14 tier checks per gateway and Playwright 3/3.
- Per-requirement evidence: [REQUIREMENTS_TRACEABILITY.md](REQUIREMENTS_TRACEABILITY.md).

## Checklist

| Area | Required before public launch | State |
|---|---|---|
| Build | All components compile in CI on clean machines | 🟡 builds on one Windows host; CI workflow written, **never run on GitHub**; legacy `p2p-ai-model-network/gateway` does not compile (excluded) |
| Tests | Unit, integration, e2e, 2-machine distributed test | 🟡 unit + live e2e on one host pass; no 2-machine, load or soak test |
| AuthN/Z | Strong password hashing, server-side sessions, API keys, real roles | 🟡 scrypt + opaque HttpOnly sessions + CSRF + DB roles in web, hash-only API keys in gateways; no Argon2id, no MFA; web gateway mode uses one service key |
| Limits | Fail-closed rate limits, caps, per-IP flood control | 🟡 per-key/IP limits, lockout, monthly/daily caps verified (e2e 429s); state is in-memory, single process |
| Transport | TLS on gateway, mTLS control plane, TLS pin | ⬜ native TLS not exercised in any recorded run; Rust gateway none; C++ node https/mTLS/pin on Linux/macOS builds (Windows plain HTTP); runtime mTLS does not build on the Windows host |
| Enrolment | Signed registration + version negotiation | 🟡 HMAC register/heartbeat and Ed25519 signed commands (NODE-SPEC); no HELLO/CHALLENGE handshake; NodeBridge translates protocols and is single-process |
| Inference | Real backend (llama.cpp with CUDA/ROCm/Vulkan/Metal), sharded 4th cluster | 🟡 inference delegated to Ollama; sharding only in C++ `smoke_two_stage`, not bridged; no GPU backend in runtime |
| API | OpenAI-compatible + tool-call surface; Ollama subset | 🟡 implemented and e2e-verified in all 4 gateways; no `/v1/embeddings`, `/api/show`, `/api/pull`, `/api/embed*`, `/api/ps` |
| Ops | Metrics, tracing, structured logs, health, backups | ⬜ health endpoints only |
| Supply chain | SBOM, pinned deps, vulnerability scans, LICENSE | 🟡 Apache-2.0 LICENSE + NOTICE; lockfiles, SBOM, dependency scans, gitleaks (full history) and trivy (images + Dockerfiles) run in CI; Actions pinned by commit SHA; base images digest-pinned; image Python deps hash-locked |
| Containers | Compose stack verified | ⬜ `docker-compose.yml` never run (no Docker on the host) |
| Docs | Tutorials, API, build, security | ✅ this docs set |

## Known blockers

Legacy gateway does not compile; mTLS unverified; Rust gateway and C++ node lack native TLS; no llama.cpp or GPU backends in the runtime; sharded inference not bridged; AMD/Intel/Apple GPU detection verified with mocks only; Docker unverified; no load/soak testing.

Full prioritized plan: [../NEXT_TODO.md](../NEXT_TODO.md).

## Release gate update — 2026-11-01
- Supply chain: SBOM + dependency-scan CI jobs added (unrun on GitHub); LICENSE chosen 2026-11-02: Apache-2.0 (see [LICENSE_PROPOSAL.md](LICENSE_PROPOSAL.md)).
- CI: previous workflow never parsed; fixed, **no green GitHub check recorded yet**.
- Still not done: llama.cpp layer sharding across nodes, real NVIDIA/AMD GPU compute (detection/selection only), real AMD hardware, mTLS, two-machine WAN, Docker compose, C++ node TLS on Windows, release scans on GitHub. Native TLS exists in Go/Python/TypeScript/Rust gateways (unit-tested with a test-only key in `P2P-AI-Gateways/Rust/tests/fixtures`, not used by any config); never exercised on WAN/real certs.
