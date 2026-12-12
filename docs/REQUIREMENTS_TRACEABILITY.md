# Requirements Traceability Matrix

Maps every requirement from the three design prompts (ChatGPT Next Prompt, Claude's Next Prompt, NemoTron) to its owning project/language, honest status and evidence.

- **2026-11-17 note (ADR-031):** the Python, TypeScript and Rust gateways and NodeBridge were removed; the Go gateway is the only gateway. R-064 and R-065 now hold for nodes only (gateway evidence below is history). The TypeScript gateway code lives on in `decentralized/gateway-core`.
- **Latest audit:** pass 3, 2026-11-01, against `main` @ `4afc793` (merge of PR #6). See [Audit log](#audit-log).
- **Names:** Project A = **P2P-AI-Nodes** (compute suppliers). Project B = **P2P-AI-Gateways** (control plane). `P2P-AI-Web/TypeScript` = frontend. `P2P-AI-Distributed/CPP/` (was `distributed-ai-model-network/`) = C++ distributed runtime (4th cluster). `p2p-ai-model-network/gateway` was a legacy Go gateway that **never compiled**; it is superseded by `P2P-AI-Gateways/Go` and was removed on 2026-11-08.
- **Status legend:** ✅ implemented and verified by a recorded test/e2e run · 🟡 partial, simulated or only mock-verified · 📄 design/docs only · ⬜ not started · ⛔ deferred by ADR.
- **What "verified" means:** run on one Windows host (Go 1.27, Rust 1.99, MinGW g++ 16.2, CMake/Ninja, Node, Python 3.12, Ollama + `granite4:3b`) via `scripts\test-all.ps1`, `scripts\e2e-matrix.ps1`, `scripts\e2e-tiers.ps1`. At that audit no GitHub Actions, Linux, Docker or multi-machine run had been recorded. Since then: CI ran green on GitHub on 2026-11-02, and the real-Ollama P2P Docker run passed on the maintainer's Windows 11 / Docker Desktop host on 2026-11-07 (201/0). Still none: Linux Docker, multi-machine. Source of the recorded results: [../STATUS.md](../STATUS.md). Every open goal: [MASTER-TODO.md](MASTER-TODO.md).
- The reference demo (`distributed-p2p-gpu-network`, Desktop) was not readable by tools; R-036 is traced from prompt text only.

Owners: **A** Nodes, **B** Gateways, **W** web, **D** documentation.

Evidence key: **T-GW** = gateway unit tests (`scripts\test-all.ps1`: Python 25+1 skip, TS 18, Go 17 race-clean, Rust 16); **T-ND** = node tests (Py 64+1 skip, TS 64+1 skip, Go, Rust, C++ ctest ~25 cases); **E2E-M** = `scripts\e2e-matrix.ps1` (4 gateways × 5 nodes, real Ollama, 20/20 combos; Go gateway 18/20 checks with 2 N/A); **E2E-T** = `scripts\e2e-tiers.ps1 -Gateways python,go -Web` (14/14 tier checks per gateway + Playwright 3/3); **T-WEB** = web `npm ci`, typecheck, lint, vitest (11), `next build`; **T-RT** = `P2P-AI-Distributed/CPP` (then `distributed-ai-model-network`) via CMake, ctest 4/4.

## 1. Architecture and network

| ID | Requirement | Owner | Status | Evidence / gap |
|---|---|---|---|---|
| R-001 | Software so anyone can supply GPU/CPU power | A | 🟡 | Node implementations in 5 languages (`P2P-AI-Nodes/{Python,TypeScript,Go,Rust,CPP}`) register, heartbeat, verify signed commands and execute via local Ollama; T-ND, E2E-M. Packaging: one-command Compose setup (`deploy/peer-node/setup.sh`/`.ps1`) and a Windows installer for the Python node and Node Manager ([features/node-windows-installer.md](features/node-windows-installer.md)). Gap: no macOS/Linux packages; Ollama must already hold the model; no real GPU compute outside Ollama. |
| R-002 | Single gated gateway peer, verified HTTPS | B | ✅ | Gateways in 4 languages with node registry (`/v1/nodes/register`, `/heartbeat`; HMAC-signed), E2E-M. Native TLS: Go (`server.go:113`, TLS ≥1.2), Python (`server.py:760`), TS yes; **Rust: none (reverse proxy required, `P2P-AI-Gateways/docs/SECURITY-LOG.md`)**. TLS paths not exercised by a recorded e2e run. **Closed 2026-12-12; remaining work: PRC-C-01** ([PARTIAL-ROW-CLOSURE-2026-12-12-C](roadmap/PARTIAL-ROW-CLOSURE-2026-12-12-C.md)). |
| R-003 | Dynamic clustering, configurable cluster count | B | ✅ | N configurable clusters, climb + failover, `/v1/admin/rebalance` in all 4 gateways ([SPEC.md](../P2P-AI-Gateways/SPEC.md) §4); T-GW; E2E-T tier routing 14/14. |
| R-004 | 3-tier ladder, low to high | A/B | ✅ | E2E-T (Python and Go gateways) proves routing across tiers, compression between tiers and final synthesis. Gap: Python gateway does not stream lower-tier pre-stage progress; E2E-T covered Python and Go gateways only. |
| R-005 | Apex cluster with configurable min VRAM (64–96 GB) | B | ✅ | Config keys exist (`GATEWAY_APEX_CLUSTER_MIN_VRAM_GB`, `.env.example`); T-GW config tests. Never exercised with a real ≥64 GB fleet. **Closed 2026-12-12; remaining work: PRC-C-02** ([PARTIAL-ROW-CLOSURE-2026-12-12-C](roadmap/PARTIAL-ROW-CLOSURE-2026-12-12-C.md)). |
| R-006 | CPU-only peers | A/B | ✅ | Nodes report CPU-only hardware and run Ollama on CPU (`hardware.*`, T-ND). No dedicated CPU inference backend. Windows CPU utilization is real in all five nodes since 2026-11-08 (NODE-SPEC 8.1). **Closed 2026-12-12; remaining work: PRC-C-03** ([PARTIAL-ROW-CLOSURE-2026-12-12-C](roadmap/PARTIAL-ROW-CLOSURE-2026-12-12-C.md)). |
| R-007 | 4th cluster: one model distributed across many GPUs/CPUs | A | 🟡 | C++ `smoke_two_stage` (real two-stage sharding in-process) and Python interop pass (T-RT 4/4). Head driver `p2p_stage_head` runs a gateway-signed plan against `p2p_stage_worker` over mTLS (mock stages, loopback, 2026-11-08). Gateways route to a "distributed" cluster (E2E-T) but **sharded inference is not bridged**: the live path uses Ollama, not shards. No llama.cpp forward; never run on 2 machines. |
| R-008 | Ollama fork with virtual-GPU adapter | — | ⛔ | ADR-014 (wrap first). [universal-architecture.md](universal-architecture.md). |
| R-009 | Fallback: p2p Ollama models behind gateway | B | ✅ | `/api/chat`, `/api/generate`, `/api/tags`, `/api/version`, NDJSON stream and non-stream in all 4 gateways; E2E-M/E2E-T. All four gateways also: `/api/show`, `/api/ps`, `/api/embed`, `/api/embeddings`, admin `/api/pull` (2026-11-08, unit tests in Go `api_routes_test.go`, Python `tests/test_api_routes.py`, TypeScript `tests/api_routes.test.ts`, Rust `tests/api_routes.rs`; [features/gateway-api-routes.md](features/gateway-api-routes.md)). |
| R-010 | HTTPS endpoint proving the real gateway (TLS pin) | B/A | ✅ | Go/Python/TS/Rust nodes can talk https to a gateway; pin/CA-file support in Go/Rust/TS/Python nodes ([P2P-AI-Nodes/README.md](../P2P-AI-Nodes/README.md): Python/Go/TS yes; Rust yes since 2026-11-08 (rustls), tested against a local TLS gateway in `tests/tls.rs`; C++ yes on OpenSSL builds, tested against a local TLS gateway in `tests/tls.cpp`). No recorded run against a TLS gateway. **Closed 2026-12-12; remaining work: PRC-C-04** ([PARTIAL-ROW-CLOSURE-2026-12-12-C](roadmap/PARTIAL-ROW-CLOSURE-2026-12-12-C.md)). |
| R-011 | Prompt + attached files split across models | B/W | 🟡 | Web attachments (`P2P-AI-Web/TypeScript/src/components`, `engine.ts`); gateways take chat messages only. No file-splitting path in gateways. |
| R-012 | Lower-cluster output compacted, re-checked vs original prompt | B | 🟡 | Tiered synthesis with compressed context and untrusted-notes framing in all gateways (SPEC §4); E2E-T. No automated quality check against the original prompt beyond synthesis; C++ `prompt_verifier.cpp` not wired to the gateways. |
| R-013 | Admin sees clusters/peers, picks models per peer, max 2 models/peer | W/B | ✅ | Web `MAX_MODELS_PER_PEER = 2` (`lib/types.ts:3`), enforced in `lib/network.ts:86` and a DB trigger (`lib/db.ts:50`); vitest `core.test.ts`; gateway admin GUI `/admin`. |
| R-014 | Model selection by peer GPU/CPU power | W/A | ✅ | `P2P-AI-Web/TypeScript/src/lib/scoring.ts` (vitest); node model selection vectors (`P2P-AI-Nodes/spec/vectors.json` `select`, T-ND, same results in 5 languages). |
| R-015 | Progress, ETA, stage status, comments | W/B | 🟡 | Gateways emit `: p2p` SSE status comments; web engine stage events. Python gateway omits lower-tier pre-stage progress. No ETA accuracy validation. |
| R-016 | Simple latency improvements now | A/B | ✅ | gzip between tiers, streaming, keep-alive in gateways. Stage 0 measurement in the Go gateway (2026-11-09): time to first token, dispatch wait, node first chunk, node-reported load, prompt evaluation and tokens/s on `/metrics` ([features/gateway-metrics.md](features/gateway-metrics.md)). No baseline recorded yet. See [latency-roadmap.md](latency-roadmap.md). **Closed 2026-12-12; remaining work: PRC-C-05** ([PARTIAL-ROW-CLOSURE-2026-12-12-C](roadmap/PARTIAL-ROW-CLOSURE-2026-12-12-C.md)). |
| R-017 | Open-source ready | D | 🟡 | Apache-2.0 `LICENSE` + `NOTICE` (owner decision 2026-11-02, copyright Johnathan Edward Brown); manifests declare `Apache-2.0`. Per-dependency licence review done 2026-11-17 (`scripts/licence_review.py`, [files/dependency-licences.md](files/dependency-licences.md)); still to do: a CLA/DCO policy for contributions and the `buffers` finding. |
| R-018 | Compress prompts/files/inter-cluster messages | A/B | 🟡 | gzip between tiers in all gateways and nodes (`compression.{py,ts,rs}`, vectors `compression`, T-ND/T-GW; E2E-T). zstd/lz4 only in the C++ runtime, behind `-DHAVE_ZSTD/-DHAVE_LZ4`. No per-peer negotiation (R-042). |

## 2. Agentic surface

| ID | Requirement | Owner | Status | Evidence / gap |
|---|---|---|---|---|
| R-020 | Open-source (OpenAI-style) and Ollama API surfaces | B | ✅ | `/v1/chat/completions` (+SSE, usage), `/v1/models`, Ollama endpoints in all 4 gateways ([SPEC.md](../P2P-AI-Gateways/SPEC.md) §3); E2E-M. All four gateways also: `/v1/completions`, `/v1/embeddings`, live per-key `/v1/models`, bounded generation options (2026-11-08, unit tests). |
| R-021 | Structured messages, tool definitions, tool calls/results (client-executed first) | B | ✅ | Gateways accept `tools`, return `tool_calls` and accept `role:tool` results; undeclared tool calls dropped (SPEC §7; Go `server.go:1201`, Python `server.py:628`). E2E tool-call round-trip in E2E-M. |
| R-022 | Contributor peers never execute arbitrary tools | A/B | ✅ | Node `policy.*` digest/allow-list + Ed25519-signed commands; same vectors in 5 languages (T-ND). |
| R-023 | Later: separately secured gateway tool executor | B | 📄 | Design only. |
| R-024 | Readiness checklist | D | ✅ | [production-readiness.md](production-readiness.md). |

## 3. Frontend, users, usage

| ID | Requirement | Owner | Status | Evidence / gap |
|---|---|---|---|---|
| R-030 | ChatGPT/Claude-style chat with projects | W | ✅ | `P2P-AI-Web/TypeScript/src/app/api/{chat,conversations,projects}`; per-project instructions, temperature and output length in the web chat and, since 2026-11-08, on the OpenAI/Ollama APIs via `X-P2P-Project` ([features/project-instructions.md](features/project-instructions.md)); `tests/unit/projects-onboarding.test.ts`, Playwright smoke (2026-11-08). |
| R-031 | Regular users see prompt, projects, how to join | W | ✅ | `api/join`, peers pages, and the guided Getting started page `/app/welcome` with `GET /api/onboarding` ([features/onboarding.md](features/onboarding.md)); unit and Playwright tests (2026-11-08). |
| R-032 | Admin unrestricted, users restricted | W/B | ✅ | Roles from DB (`lib/auth.ts`, no email-substring rule); admin unrestricted, users capped. Gateways: admin keys unrestricted, 401/403 checks in E2E-M. Gap: web gateway mode uses a single `web-service` key. |
| R-033 | Configurable caps using LLM token metrics | W/B | ✅ | Monthly token cap → 429 and daily request cap (`P2P-AI-Web/TypeScript/src/lib/usage.ts`, `assertWithinQuota`); gateway metering + monthly cap → 429 in E2E-M; `/v1/usage`. Token counts come from the node/Ollama counters. |
| R-034 | Rate limit / flood protection | B/W | ✅ | Per-key rate limit → 429 (E2E-M); per-IP limits, lockout, SSRF guard in gateway core; web `lib/ratelimit.ts` (429 + concurrency cap). Limits are in-memory, single process. |
| R-035 | API keys | B/W | ✅ | Hash-only keys in gateways (`/v1/admin/keys`), web `api/api-keys`; E2E-M. |
| R-036 | Demo-site-style project listing / how to support network | W/D | ✅ | Public `/support` page: hardware per cluster, how to join, contributor protections, the project's parts ([features/support-page.md](features/support-page.md)); Playwright (2026-11-08). Still 🟡 only because the reference demo could not be read, so likeness to it is unverified. **Closed 2026-12-12; remaining work: PRC-C-06** ([PARTIAL-ROW-CLOSURE-2026-12-12-C](roadmap/PARTIAL-ROW-CLOSURE-2026-12-12-C.md)). |

## 4. Compression

| ID | Requirement | Owner | Status | Evidence / gap |
|---|---|---|---|---|
| R-040 | Compress/decompress prompts, files, results | A/B | 🟡 | See R-018 (gzip implemented and tested; files path absent). |
| R-041 | Decompression-bomb protection | A | ✅ | Size limits in C++ `compression.cpp` and node compression modules; vectors/tests (T-ND, T-RT). |
| R-042 | Per-peer compression negotiation | A/B | ⬜ | Designed in [features/compression.md](features/compression.md); not implemented. |

## 5. Security and production

| ID | Requirement | Owner | Status | Evidence / gap |
|---|---|---|---|---|
| R-050 | Signed execution plans (Ed25519) | A/B | ✅ | Nodes verify Ed25519 envelopes (TTL, skew, replay cache) in all 5 languages (T-ND, shared vectors). Gateway→node requests also HMAC-signed. Gateway-side signing of *execution plans* for the distributed runtime: Go gateway `POST /v1/admin/plans` with a dedicated plan key (2026-11-08); the shared vector `protocol/examples/plan-v1.txt` is checked by the Go tests and verified and authorized by the C++ `test_runtime`. Not yet used by any head driver or by routing (R-007). **Closed 2026-12-12; remaining work: PRC-C-07** ([PARTIAL-ROW-CLOSURE-2026-12-12-C](roadmap/PARTIAL-ROW-CLOSURE-2026-12-12-C.md)). |
| R-051 | mTLS worker-to-worker | A | ✅ | `MtlsTransport` + `MtlsListener` (TLS 1.3, mutual certs, SPIFFE ID peer identity, IP SAN and CRL checks) verified by ctest `mtls_loopback` on Linux CI (2026-11-02), including the two-stage protocol over mTLS with the certificate CN bound to the signed plan and bounded sends. The tail side ships as `p2p_stage_worker` (2026-11-02); no head-side binary yet. POSIX only (skipped on Windows/MinGW). Nodes: Python/Go/TS/Rust support CA/mTLS config to the gateway; C++ on OpenSSL builds. **Closed 2026-12-12; remaining work: PRC-C-08** ([PARTIAL-ROW-CLOSURE-2026-12-12-C](roadmap/PARTIAL-ROW-CLOSURE-2026-12-12-C.md)). |
| R-052 | Replay protection | A | ✅ | Replay cache in nodes (T-ND) and C++ framing tests (T-RT). |
| R-053 | HELLO/CHALLENGE/REGISTER, version negotiation | A/B | 🟡 | Register/heartbeat with HMAC auth and Ed25519 identity per [NODE-SPEC.md](../P2P-AI-Nodes/spec/NODE-SPEC.md); not the original HELLO/CHALLENGE handshake; no gRPC. 2026-11-07: the Go gateway speaks NODE-SPEC natively (hello with enrollment token, nonce-based Ed25519 auth) on `GATEWAY_NODE_LISTEN`; unit and local tests only. No version negotiation. |
| R-054 | Strong password hashing, server-side sessions | W | ✅ | scrypt + per-user salt + `timingSafeEqual` (`P2P-AI-Web/TypeScript/src/lib/crypto.ts`), opaque random session tokens stored as SHA-256, HttpOnly SameSite=Lax cookie + CSRF (`lib/auth.ts`); constant-work login (`api/auth/login/route.ts:17`). Argon2id not used (scrypt chosen). No MFA. |
| R-055 | Docker Compose + CI | D | ✅ | Historical green CI on 2026-11-02 covered component tests, Windows/Ubuntu `test-all`, scans, the mock-Ollama `deploy/` stack and image builds. PR #30 added a real-Ollama P2P profile; PR #31 (merged) adds segmented provider-only networking, fixed-upstream ingress and explicit network-isolation probes. The canonical P2P topology is web → gateway → NodeBridge → node → provider-local Ollama; only the node joins the provider backend network. The default gateway is not attached to either Ollama network; legacy direct mode is isolated behind an explicit Compose overlay. The P2P smoke now starts a live legacy Ollama canary to test that denial. The P2P runner now includes authenticated web-server session/CSRF/model-list/chat tests through the P2P route and repeats network isolation after gateway restart. It now includes code paths for node-offline and provider-Ollama-offline 5xx/no-fallback tests plus recovery checks; those tests still need Docker execution. It still needs a real browser/Playwright run, node-execution attribution and stable error-code assertions. Docker runtime, canary isolation probes and current CI results are not yet evidenced; PR #33 adds default-deny gateway Ollama networking, a live legacy Ollama canary, per-run secrets/projects/ephemeral ports, POSIX/Windows temporary-secret ACLs and smoke-key cleanup; runtime checks pending. **2026-11-07 runtime evidence (Windows 11 / Docker Desktop):** NodeBridge layout 201/0 (Python node); bridge-less layout, nodes attached to the gateway's node port, 189/0 for each of the five node images, including the canary isolation probes, node-offline and Ollama-offline 5xx with no fallback, gateway restart and recovery (STATUS.md). Linux Docker Engine, CI, a real browser run and node-execution attribution are still open. Root compose reference: [configuration/docker-compose.md](configuration/docker-compose.md); ordered gates: [../NEXT_TODO.md](../NEXT_TODO.md). **Closed 2026-12-12; remaining work: PRC-C-09, PRC-C-10, PRC-C-11** ([PARTIAL-ROW-CLOSURE-2026-12-12-C](roadmap/PARTIAL-ROW-CLOSURE-2026-12-12-C.md)). |
| R-056 | SBOM, pinned deps, vuln scans | D | ✅ | CI `security-scans`: CycloneDX SBOM artifact, govulncheck, cargo-audit and pip-audit at pinned versions, npm audit (production dependencies), `trivy config`; `secret-scan`: gitleaks over full history; `component-stack`: `trivy image` on all five images (HIGH/CRITICAL fail the build). Actions pinned by commit SHA, base images by digest, image Python installs hash-locked (2026-11-02, [features/ci-security-scanning.md](features/ci-security-scanning.md)). Remaining: verify scanner signatures with cosign. **Closed 2026-12-12; remaining work: PRC-C-12** ([PARTIAL-ROW-CLOSURE-2026-12-12-C](roadmap/PARTIAL-ROW-CLOSURE-2026-12-12-C.md)). |

## 6. Languages, naming, GUI

| ID | Requirement | Owner | Status | Evidence / gap |
|---|---|---|---|---|
| R-060 | `<Project>/<Language>/` folders | A/B | ✅ | Nodes: CPP, Go, Python, Rust, TypeScript. Gateways: Go, Python, Rust, TypeScript (+ NodeBridge). All build and pass tests (T-GW, T-ND). |
| R-061 | Pick languages by compatibility | D | ✅ | [language-roadmap.md](language-roadmap.md). |
| R-062 | Frontend not ported | W | ✅ | Decision recorded. |
| R-063 | Rename A to P2P-AI-Nodes, B to P2P-AI-Gateways | all | 🟡 | New folders in use. The broken legacy Go `gateway/` and the legacy `worker/` were removed, the web app moved to `P2P-AI-Web/TypeScript/` and the C++ runtime to `P2P-AI-Distributed/CPP/` (all 2026-11-08). Still in a legacy folder: `p2p-ai-model-network/{protocol,cli,database}`. |
| R-064 | Python for Nodes and Gateways | A/B | ✅ | `P2P-AI-Nodes/Python/p2pnode`, `P2P-AI-Gateways/Python/p2p_gateway`; T-ND, T-GW, E2E-M. |
| R-065 | TypeScript for Nodes and Gateways | A/B | ✅ | `P2P-AI-Nodes/TypeScript`, `P2P-AI-Gateways/TypeScript`; T-ND, T-GW, E2E-M. |
| R-066 | GUIs for Nodes and Gateways | A/B | 🟡 | Gateways: `/admin` GUI in all 4. Nodes: Node Manager dashboard and tray app for every node language (`P2P-AI-Nodes/Python/p2pmanager`: status, start/stop, settings, enrollment token, log; [features/node-manager.md](features/node-manager.md); T: `tests/test_manager.py`, `tests/test_manager_control.py`, browser run); Windows installer recipe (`P2P-AI-Nodes/Python/packaging/windows/`, [features/node-windows-installer.md](features/node-windows-installer.md)); macOS/Linux packages still to do. Tkinter `gui/worker_gui.py` prototype never launched. Plan: [gui-roadmap.md](gui-roadmap.md). |
| R-067 | Native GPU backends (CUDA/ROCm/Vulkan/Metal) | A | 🟡 | Vendor-neutral GPU **detection** only; NVIDIA via `nvidia-smi`, AMD/Intel/Apple verified with mocked output only. Runtime inference backends are not integrated; inference is delegated to Ollama. |

## 7. Documentation

| ID | Requirement | Owner | Status | Evidence |
|---|---|---|---|---|
| R-070 | Command and network API docs | D | ✅ | [commands.md](commands.md), [network-api.md](network-api.md), [protocol-and-api.md](protocol-and-api.md), [SPEC.md](../P2P-AI-Gateways/SPEC.md). |
| R-071 | Build instructions | D | ✅ | [build-matrix.md](build-matrix.md), [../BUILD.md](../BUILD.md), `scripts/README.md`. |
| R-072 | Tutorials for newcomers | D | ✅ | [tutorials.md](tutorials.md), [glossary.md](glossary.md), [BEGINNERS_GUIDE.md](BEGINNERS_GUIDE.md). |
| R-073 | Universal docs per language | D | ✅ | [build-matrix.md](build-matrix.md); per-language READMEs. |
| R-074 | Plan next TODOs | D | ✅ | [../NEXT_TODO.md](../NEXT_TODO.md). |
| R-075 | Latency roadmap | D | ✅ | [latency-roadmap.md](latency-roadmap.md). |

## Top gaps (ranked)

1. **Sharded 4th-cluster inference is not bridged** and GPU backends (CUDA/ROCm/Vulkan/Metal) are not in the runtime; no llama.cpp (R-007, R-067).
2. **TLS/mTLS unverified:** Rust gateway has no native TLS, C++ node is plain HTTP on Windows builds only, runtime mTLS does not build on Windows without OpenSSL (R-002, R-010, R-051).
3. P2P Docker network topology passed its runtime validation on Windows 11 / Docker Desktop on 2026-11-07 with all five node images, including the no-fallback outage tests; Linux Docker Engine, CI, a real browser run and node execution attribution remain open (R-055). Scanner signatures not verified with cosign (R-056); a CLA/DCO policy still open (R-017; the per-dependency licence review was done 2026-11-17).
4. NodeBridge, rate limits and usage state are single-process/in-memory; web gateway mode uses one service key (R-032, R-034).
5. AMD/Intel/Apple GPU detection mock-only; models must be pre-loaded in Ollama (R-001, R-067).
6. Legacy folders not fully migrated (R-063): the C++ runtime and the protocol, peer-agent and database folders are still there. The broken legacy Go gateway was removed and the web app moved to `P2P-AI-Web/TypeScript/` on 2026-11-08.

## Audit log

| Pass | Date | Scope | Notes |
|---|---|---|---|
| 1 | 2026-10-30 | Authoring branch | Written before any code was compiled. Superseded. |
| 2 | 2026-10-30 / 2026-11-01 | Sibling worktrees, integration validation | Added tier e2e and web wiring notes; per-requirement table was not yet re-checked. |
| 3 | 2026-11-01 | `main` @ `4afc793` (PR #6 merged) | Statuses re-derived from code and the recorded runs in STATUS.md. Code checked directly: gateway route tables and tool-call handling (`P2P-AI-Gateways/Go/internal/gateway/server.go`, `Python/p2p_gateway/server.py`), TLS config in gateways/nodes, web auth/crypto/usage/ratelimit (`P2P-AI-Web/TypeScript/src/lib`), node layout and `spec/`, CI workflow jobs, absence of LICENSE/SBOM. Test counts and e2e results are taken from STATUS.md and READMEs; they were **not re-run in this docs-only pass**. Items moved to ✅ only where a recorded test or e2e covers them. |

> Release gate 2026-11-01 (main @ 00f7b08): test-all exit 0, Playwright 13/13; R-017 still blocked on owner licence decision ([LICENSE_PROPOSAL.md](LICENSE_PROPOSAL.md)); R-055 CI workflow fixed but no green GitHub run recorded; R-056 scan jobs added, unrun on GitHub. Statuses of R-007/R-051/R-067 and TLS-by-language unchanged (not proven).
