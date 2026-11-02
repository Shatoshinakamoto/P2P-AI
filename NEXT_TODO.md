# P2P-AI — Next TODO List

Prioritized plan after PR #6 (audit pass 3, 2026-11-01). Per-requirement status: [docs/REQUIREMENTS_TRACEABILITY.md](docs/REQUIREMENTS_TRACEABILITY.md). Names: **P2P-AI-Nodes**, **P2P-AI-Gateways**.

## Done and verified (see STATUS.md for evidence)
- Web auth hardening: scrypt, opaque server-side sessions, CSRF, DB roles; usage caps and rate limits (vitest, Playwright).
- OpenAI `/v1/*`, Ollama endpoints and client-executed tool calls in all 4 gateways; 20/20 e2e matrix.
- Nodes in Python, TypeScript, Go, Rust, C++ with shared conformance vectors.
- Python and TypeScript ports of both projects; live 3-tier + 4th-cluster routing; web wired to gateways.
- NodeBridge unit tests (15) and `scripts/test-all` / CI jobs written.

## P0 — Blockers before public exposure
- [x] LICENSE: Apache-2.0, copyright Johnathan Edward Brown (2026-11-02); `LICENSE`, `NOTICE`, manifest `license` fields.
- [x] gitleaks (full history) and trivy (image + config) in CI, Actions pinned by commit SHA, scanners SHA-256 pinned (2026-11-02; docs/features/ci-security-scanning.md). Base images digest-pinned and image Python installs hash-locked (2026-11-02). Remaining: verify scanner signatures (cosign).
- [ ] (Gateway native TLS merged in PR #10, unverified on WAN) TLS for the C++ node; exercise every TLS/pin/CA path in a recorded run (R-002, R-010).
- [x] Upgrade cpp-httplib (C++ node) 0.18.3 -> 0.62.0 (2026-11-02).
- [ ] C++ node TLS on Windows (static MinGW OpenSSL) or document the sidecar.
- [~] mTLS verified on Linux by ctest `mtls_loopback` (2026-11-02), including the two-stage protocol over mTLS with certificate-to-plan identity binding and `send()` deadlines on both transports. The tail-stage worker binary `p2p_stage_worker` serves it (2026-11-02, docs/commands/p2p-stage-worker.md). Remaining: a head-side binary or gateway integration that issues plans and drives `StageHead`, Windows support, and fixing or retiring the runtime `Makefile` (R-051).
- [x] First **green** GitHub Actions run (R-055): main first ran fully green on 2026-11-02 (after PR #22), including `test-all` (Windows and Ubuntu), `security-scans`, `component-stack` and image publishing to GHCR. Keep it green: the trivy and gitleaks gates added in #24 are blocking.
- [ ] **CI is not running (2026-11-02, from 17:30 UTC).** Every job of runs 70-73 (the #25, #26 and #27 merges and #27's last push) failed within 1-3 seconds without being given a runner, so there are no logs. The repository is private, and a full run bills roughly 80 minutes (run 69: 44 Linux minutes plus the 17-minute Windows `test-all` leg, which counts double). The likely cause is the account's Actions minutes or spending limit, not the code: check the annotation on any failed job and Settings > Billing. Until a run passes, the #25 base-image bumps are verified only locally: Python 3.13 locks resolve; Ubuntu 26.04 package names exist; the runtime builds with g++-14. The node 26 web image and GCC 15 are untested.
- [~] Docker/compose verification on a host with Docker (R-055): CI starts the `deploy/` stack and runs its smoke test, and builds and scans every root-compose image. The new `compose-smoke` job starts the root compose stack (Ollama with a real model, gateway, web) and runs `scripts/compose-smoke.py` (2026-11-02). Check this off once that job has passed on GitHub.
- [~] Persistent/shared state: Go gateway rate limits, usage and API keys shared via Redis (`GATEWAY_REDIS_URL`, 2026-11-02). Node registry, job status and per-key concurrency limits shared too (2026-11-02; the global limit stays per replica by design). Remaining: NodeBridge state, Python/TS/Rust gateways.

## P1 — Core functionality gaps
- [ ] Bridge sharded 4th-cluster inference (C++ runtime two-stage) into the live path; test on 2 machines (R-007).
- [ ] llama.cpp backend and GPU backends (CUDA, ROCm/HIP, Vulkan, Metal) in the runtime; real AMD/Intel/Apple hardware verification (`amd-smi`, DXGI) (R-067).
- [ ] Converge node↔gateway protocol (gateways speak NODE-SPEC, or nodes speak `/v1/nodes/register`) and retire NodeBridge (R-053).
- [ ] Per-peer compression negotiation; zstd/lz4 on the wire (R-042).
- [ ] Python gateway: stream lower-tier pre-stage progress; web gateway mode: per-user keys instead of one `web-service` key.
- [ ] Model provisioning (nodes require models pre-loaded in Ollama).
- [ ] Missing endpoints: `/v1/embeddings`, `/api/show`, `/api/pull`, `/api/embed*`, `/api/ps`.
- [ ] Fix or delete legacy `p2p-ai-model-network/gateway`; finish migrating legacy folders (R-063).
- [x] Root `docker-compose.yml`: unused PostgreSQL service and credential removed, web SQLite on the `web_data` volume, DEPLOYMENT.md, web README and quickstart corrected (2026-11-02; docs/configuration/docker-compose.md).
- [ ] Windows CPU utilisation in Go/Rust/C++ nodes; owner-only ACL for the C++ identity key file on Windows. (POSIX key file permissions done 2026-11-02.)

## P2 — Product and GUI
- [ ] Launch and test the Python node GUI; build GUIs per [docs/gui-roadmap.md](docs/gui-roadmap.md) (node wizard, gateway config editor, fleet view).
- [ ] Web: per-project instructions, onboarding page, MFA, Argon2id evaluation.
- [ ] Conformance suite extension (golden frames, API fixtures) across languages ([docs/language-roadmap.md](docs/language-roadmap.md)).
- [ ] Compare against the reference demo `distributed-p2p-gpu-network` (R-036; not readable so far).

## P3 — Operations and scale
- [~] Prometheus metrics: done in the Go gateway (`/metrics` behind `GATEWAY_METRICS_TOKEN`, 2026-11-02; docs/features/gateway-metrics.md). Remaining: the other gateways and the web app, OpenTelemetry tracing, structured logs, latency benchmarks per [docs/latency-roadmap.md](docs/latency-roadmap.md).
- [ ] Load/soak tests; checkpoint/recovery; WAN-aware scheduling.
- [ ] Trust domains, reputation, abuse reporting; gateway tool executor (R-023).
- [ ] Decide on Ollama fork (ADR-014).

## Definition of done (first public release)
All items in [docs/production-readiness.md](docs/production-readiness.md) are ✅.

## Contributing
Pick an item, branch, add tests, update docs and the traceability matrix, open a PR ([CONTRIBUTING.md](CONTRIBUTING.md)). Good first issues: LICENSE/CI scans, missing Ollama endpoints, docs fixes.
