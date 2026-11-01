# Requirements Traceability Matrix

Maps every requirement from the three design prompts (ChatGPT Next Prompt, Claude's Next Prompt, NemoTron) to its owning project/language, honest status and evidence.

- **Audit pass 1:** 2026-10-30, this branch only (see [Audit log](#audit-log)).
- **Names:** Project A = **P2P-AI-Nodes** (compute suppliers, data plane). Project B = **P2P-AI-Gateways** (control plane). `web/` = frontend. Legacy folders `distributed-ai-model-network/` (A) and `p2p-ai-model-network/` (B) still hold much of the real code while it migrates into the language folders; paths below name where code lives today.
- **Status legend:** ✅ implemented + tests exist · 🟡 partial/simulated · 📄 design/docs only · ⬜ not started · ⛔ deferred by ADR.
- **Nothing has been compiled or run end to end** (no g++/Go/npm on the authoring machine; see [../STATUS.md](../STATUS.md)). ✅ means source and tests exist and look complete on review, not that CI passed.
- The reference demo (`distributed-p2p-gpu-network`, Desktop) was not readable in this session; R-036 is traced from prompt text only and needs a manual check.

Owners: **A** Nodes, **B** Gateways, **W** web (TypeScript only, not ported by design), **D** documentation.

## Audit pass 2 — integration validation (2026-11-01)

The "nothing compiled" caveat above is **superseded** for: gateways (Go/Rust/Python/TS), nodes (Python/TS/Go/Rust/C++), C++ runtime (CMake/ctest 4/4), web, worker — all built and tested on Windows; and a 20-combination live e2e (gateway × node, real Ollama) covering auth, rate/usage caps, OpenAI + Ollama endpoints, streaming and client-executed tool calls. Evidence: [../STATUS.md](../STATUS.md), `scripts/e2e-matrix.ps1`, `scripts/e2e_check.py`. Still unverified live: mTLS, TLS on Rust gateway/C++ node, GPU backends in the runtime (NVIDIA CUDA, AMD ROCm/HIP, Vulkan, Metal not integrated; AMD detection mock-tested only), Docker, true sharded distributed inference. Now verified live (2026-11-01 follow-up, `scripts/e2e-tiers.ps1 -Web`): 3-tier + 4th-cluster routing, compression between tiers, final synthesis, and web↔gateway (Playwright 3/3).

## 1. Architecture and network

| ID | Requirement | Owner | Status | Evidence / gap |
|---|---|---|---|---|
| R-001 | Software so anyone can supply GPU/CPU power | A | 🟡 | `P2P-AI-Nodes/Python/src/worker.py` (register + heartbeat only), C++ runtime `distributed-ai-model-network/runtime/`. No installer; no Go/Rust/TS node. |
| R-002 | Single gated gateway peer, verified HTTPS | B | 🟡 | `P2P-AI-Gateways/Go/cmd/gateway/main.go`: plain HTTP, no TLS config, no peer registry (`handler.go` Tags has placeholder `AvailablePeers: 1`). `control.proto` schema only; no gRPC server. |
| R-003 | Dynamic clustering, configurable cluster count | B/W | 🟡 | `p2p-ai-model-network/gateway/internal/cluster/scheduler.go` + tests; `GATEWAY_TARGET_CLUSTER_SPLITS` (1–8); Python `_assign_to_cluster`; `web/src/lib/network.ts`. Not tied to live peers. |
| R-004 | 3-tier ladder, low to high | A/B | 🟡 | Scheduler `Tier`, `cluster_planner.cpp`; `web/src/lib/engine.ts` simulates stages. No real multi-tier execution. |
| R-005 | Apex cluster with configurable min VRAM (64–96 GB) | A/B | 🟡 | `GATEWAY_APEX_CLUSTER_MIN_VRAM_GB` (0–128), `Tier.MinVRAMGB`. Not derived from live fleet. |
| R-006 | CPU-only peers | A/B | 🟡 | `GATEWAY_ENABLE_CPU_OFFLOAD_CLUSTER`, worker `--compute-mode cpu`. No CPU inference backend in Python/Go worker. |
| R-007 | 4th cluster: one model distributed across many GPUs/CPUs | A | 🟡 | C++ `execution_plan`, `stage_runner`, `tcp_channel`, `mtls_transport`, smoke test. `llama_adapter.cpp` forward is a **stub**; no GPU backend yet (NVIDIA CUDA, AMD ROCm/HIP, Vulkan, Metal planned via `BackendKind`); never run on 2 machines. |
| R-008 | Ollama fork with P2PNetworkGPU virtual-GPU adapter | — | ⛔ | ADR-014 (wrap first, fork only after gap analysis). See [universal-architecture.md](universal-architecture.md). |
| R-009 | Fallback: p2p Ollama models behind gateway, full Ollama endpoint | B | 🟡 | `internal/ollama/{handler,local,adapter}.go`: `POST /api/chat`, `/api/generate`, `GET /api/tags`, `GET /health`; `handler_test.go`. One local adapter only; missing `/api/show`, `/api/pull`, `/api/embed*`, `/api/ps`, `/api/version`. |
| R-010 | HTTPS endpoint proving the real gateway (TLS pin) | B | 📄 | Worker has `--tls-pin` flag; Go gateway has no TLS; pin not verified in Python worker. |
| R-011 | Prompt + attached files split across models | B/W | 🟡 | Web attachments (`chat-client.tsx`, `engine.ts`). Gateway `InferenceRequest` has no file fields. |
| R-012 | Lower-cluster output compacted, re-checked vs original prompt | A | 🟡 | `prompt_verifier.cpp`, `compression.cpp`; not wired into gateway flow. |
| R-013 | Admin sees clusters/peers, picks models per peer, max 2 models/peer | W/B | 🟡 | `web/src/app/app/{clusters,peers,models}`; `GATEWAY_STRICT_MAX_MODELS_PER_PEER`; `worker/internal/policy` enforces cap (tests). Web API enforcement unverified. |
| R-014 | Model selection by peer GPU/CPU power | W | 🟡 | `web/src/lib/scoring.ts` heuristic. |
| R-015 | Progress, ETA, stage status, comments | W | 🟡 | `engine.ts` stage events, SSE `api/chat/route.ts`; simulated unless `OLLAMA_URL` set. |
| R-016 | Simple latency improvements now | A/B | 🟡 | `docs/features/latency-optimization.md`; TCP_NODELAY/buffers/credit flow in `tcp_channel.cpp`. No benchmarks. See [latency-roadmap.md](latency-roadmap.md). |
| R-017 | Open-source ready | D | 🟡 | **No LICENSE file.** Needs a decision and file. |
| R-018 | Compress prompts/files/inter-cluster messages | A/B | 🟡 | `compression.cpp` zstd/lz4/none (needs `-DHAVE_ZSTD/-DHAVE_LZ4`); Go `internal/compression/config.go` config only; web simulates. No wire negotiation. |

## 2. Agentic surface

| ID | Requirement | Owner | Status | Evidence / gap |
|---|---|---|---|---|
| R-020 | Open-source (OpenAI-style) and Ollama API surfaces | B | 🟡 | Ollama subset only (R-009). **No `/v1/*` in code.** Spec: [protocol-and-api.md](protocol-and-api.md). |
| R-021 | Structured messages, tool definitions, tool calls/results (client-executed first) | B | ⬜ | No `tools`/`tool_calls`/`role:tool` in `types.go` or web API. |
| R-022 | Contributor peers never execute arbitrary tools | A/B | 🟡 | ADR-004; `worker/internal/policy` digest allow-list + tests. Tool surface absent. |
| R-023 | Later: separately secured gateway tool executor | B | ⬜ | Design only. |
| R-024 | Readiness checklist | D | ✅ | [production-readiness.md](production-readiness.md). |

## 3. Frontend, users, usage

| ID | Requirement | Owner | Status | Evidence / gap |
|---|---|---|---|---|
| R-030 | ChatGPT/Claude-style chat with projects | W | 🟡 | `chat-client.tsx`, `api/{conversations,messages,projects}`. No per-project instructions field. |
| R-031 | Regular users see prompt, projects, how to join | W | 🟡 | `api/supply`, peers page. No onboarding page. |
| R-032 | Admin unrestricted, users restricted | W | 🟡 | `api/usage` returns `admin_unrestricted`; `api/admin` checks role. **Security gap:** session is an unsigned JSON cookie `p2p-session` (`api/auth/route.ts`); login does not verify a password; role is "admin" if email contains "admin" (CWE-287, CWE-565). |
| R-033 | Configurable caps using existing LLM token metrics | W | 🟡 | Monthly token/request caps per project in `api/usage`; `set_user_limits` is a no-op; token counts estimated. |
| R-034 | Rate limit / flood protection | B/W | 🟡 | `api/rate-limit`; Python `rate_limit_*` fields; Go gateway has only a body-size cap. **`web/src/lib/auth.ts` fails open** on errors (CWE-636). |
| R-035 | API keys | W | 🟡 | `api/api-keys` exists; Go gateway does not accept them. |
| R-036 | Demo-site-style project listing / how to support network | W/D | 🟡 | Unverified (demo unreadable); see [tutorials.md](tutorials.md). |

## 4. Compression

| ID | Requirement | Owner | Status | Evidence / gap |
|---|---|---|---|---|
| R-040 | Compress/decompress prompts, files, results | A | 🟡 | See R-018. |
| R-041 | Decompression-bomb protection | A | ✅ | `compression.cpp` size checks; `tests/test_runtime.cpp`. |
| R-042 | Per-peer compression negotiation | A/B | ⬜ | Designed in [features/compression.md](features/compression.md). |

## 5. Security and production

| ID | Requirement | Owner | Status | Evidence / gap |
|---|---|---|---|---|
| R-050 | Signed execution plans (Ed25519) | A | 🟡 | `ed25519_verifier.cpp` (libsodium, fail-closed). Gateway side signing not implemented. |
| R-051 | mTLS worker-to-worker | A | 🟡 | `mtls_transport.cpp` (TLS 1.3 + CRL); untested with real peers. |
| R-052 | Replay protection | A | ✅ | `distributed-ai-model-network/docs/features/framing-and-replay.md`, tests. |
| R-053 | HELLO/CHALLENGE/REGISTER, version negotiation | A/B | ⬜ | Open in `distributed-ai-model-network/docs/TODO.md`; Python worker registers over plain HTTP. |
| R-054 | Argon2id/bcrypt passwords, signed sessions | W | ⬜ | See R-032. |
| R-055 | Docker Compose + CI | D | 🟡 | `docker-compose.yml`, `.github/workflows/ci-cd.yml` (other workstream); not exercised. |
| R-056 | SBOM, pinned deps, vuln scans | D | ⬜ | Commands in [build-matrix.md](build-matrix.md#security-scans). |

## 6. Languages, naming, GUI

| ID | Requirement | Owner | Status | Evidence / gap |
|---|---|---|---|---|
| R-060 | `<Project>/<Language>/` folders | A/B | 🟡 | Folders exist. Substantial code only in Nodes/CPP (legacy path) and Gateways/Go; Python is a thin prototype; Go/Rust/TS (Nodes) and Rust/TS (Gateways) are README stubs. |
| R-061 | Pick languages by compatibility | D | ✅ | [language-roadmap.md](language-roadmap.md). |
| R-062 | Frontend not ported | W | ✅ | Decision recorded. |
| R-063 | Rename A to P2P-AI-Nodes, B to P2P-AI-Gateways | all | 🟡 | New folders exist; legacy folders remain pending migration. Root docs now use new names. |
| R-064 | Python for Nodes and Gateways | A/B | 🟡 | `worker.py`, `gateway.py`. **`gateway.py` calls `uvicorn.run(self, …)` but defines no FastAPI routes**; `model_loader.py` simulates metadata loading. |
| R-065 | TypeScript for Nodes and Gateways | A/B | ⬜ | README only. |
| R-066 | GUIs for Nodes and Gateways | A/B | 🟡 | Tkinter prototypes `worker_gui.py`, `admin_dashboard.py`; plan in [gui-roadmap.md](gui-roadmap.md). |

## 7. Documentation

| ID | Requirement | Owner | Status | Evidence |
|---|---|---|---|---|
| R-070 | Command and network API docs | D | ✅ | [commands.md](commands.md), [network-api.md](network-api.md), [protocol-and-api.md](protocol-and-api.md). |
| R-071 | Build instructions | D | ✅ | [build-matrix.md](build-matrix.md), [../BUILD.md](../BUILD.md). |
| R-072 | Tutorials for newcomers | D | ✅ | [tutorials.md](tutorials.md), [glossary.md](glossary.md), [BEGINNERS_GUIDE.md](BEGINNERS_GUIDE.md). |
| R-073 | Universal docs per language | D | ✅ | [build-matrix.md](build-matrix.md); per-language READMEs owned by project sessions. |
| R-074 | Plan next TODOs | D | ✅ | [../NEXT_TODO.md](../NEXT_TODO.md). |
| R-075 | Latency roadmap | D | ✅ | [latency-roadmap.md](latency-roadmap.md). |

## Top gaps (ranked)

1. **Security blocker:** forgeable cookie sessions, no password check, role by email substring, fail-open limits (R-032, R-034, R-054).
2. No OpenAI-compatible or tool-call surface (R-020, R-021).
3. Distributed inference is a stub; no GPU backend (CUDA/ROCm/Vulkan/Metal) (R-007).
4. Gateway has no peer registry, gRPC or TLS, so clusters are simulated (R-002–R-004).
5. Python gateway serves no HTTP; Go/Rust/TS ports not started (R-060, R-064, R-065).
6. Nothing compiled/CI-verified; no LICENSE; no SBOM (R-017, R-055, R-056).

## Audit log

| Pass | Date | Scope | Notes |
|---|---|---|---|
| 1 | 2026-10-30 | This branch | Sibling worktrees were not inspected yet. |
| 2 | 2026-10-30 | Sibling worktrees (read-only) | Only one sibling had committed (`shatoshinakamoto-distributed-ai-runtime`: "fix Result<void>, Codec name clash, rewrite compression with adaptive tagged wire format" → R-018/R-040 evidence improves to an adaptive tagged wire format in `compression.cpp`; not yet merged, status stays 🟡 until built). Uncommitted work in progress: Nodes `spec/` (R-053/R-060), Gateways `SPEC.md` and a new `Python/p2p_gateway/` package replacing `gateway.py` (R-064 — re-check HTTP routes once committed), web being restructured/moved (R-032/R-054 — re-check auth fixes), toolchains/CI (`scripts/`, Makefile, compose, `test_integration.py`; R-055). **Statuses above are not upgraded for uncommitted work.** Re-run after merge: `git branch -a`, then re-verify every path in this file. |
