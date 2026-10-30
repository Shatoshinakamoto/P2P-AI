# P2P-AI — Next TODO List

Prioritized plan after the documentation pass. Status per requirement: [docs/REQUIREMENTS_TRACEABILITY.md](docs/REQUIREMENTS_TRACEABILITY.md). Renames: Project A = **P2P-AI-Nodes**, Project B = **P2P-AI-Gateways**.

## P0 — Security blockers (before any public exposure)
- [ ] Web auth: verify passwords (Argon2id/bcrypt), signed/encrypted HttpOnly SameSite session cookies, remove role-by-email-substring (`web/src/app/api/auth/route.ts`) — CWE-287/565/639.
- [ ] Make rate-limit and usage-cap checks fail **closed** (`web/src/lib/auth.ts`).
- [ ] Gateway: TLS listener, API-key authentication, per-key/IP rate limiting, in Go.
- [ ] Enrolment protocol: HELLO/CHALLENGE/REGISTER, version negotiation, TLS pin verification in all node languages.
- [ ] Add LICENSE; add SBOM + `govulncheck`/`pip-audit`/`npm audit`/`trivy`/`gitleaks` to CI.

## P1 — Make it build and run
- [ ] Install toolchains (g++ 12+, Go 1.22+, Node 20+, Docker); run every command in [docs/build-matrix.md](docs/build-matrix.md); fix compile errors.
- [ ] Run `python3 test_integration.py` and `docker-compose up`; record results in STATUS.md.
- [ ] Finish migration of legacy folders into `P2P-AI-Nodes/<Lang>` and `P2P-AI-Gateways/<Lang>`; keep one canonical copy.
- [ ] Python gateway: define real FastAPI routes (currently none).

## P2 — Core functionality
- [ ] Real peer registry + scheduler wired to live nodes (remove placeholder `AvailablePeers`).
- [ ] Real inference: llama.cpp adapter `forward`, CudaBackend, CPU backend; test on 2 machines; benchmark 1 vs 2 GPU.
- [ ] OpenAI-compatible `/v1/*` and missing Ollama endpoints (`show`, `ps`, `version`, `embed`).
- [ ] Agentic tool-call surface (client-executed), schema validation, size caps.
- [ ] Usage metering from real token counts; configurable per-user caps.
- [ ] Compression wired on the wire with per-peer negotiation and adaptive policy.
- [ ] Enforce max 2 models/peer in web API; per-project instructions in chat.

## P3 — Languages and GUI
- [ ] Conformance test suite (golden frames, signed plans, API fixtures).
- [ ] Gateways: Python (working), TypeScript, Rust. Nodes: Python (real inference), Rust, then Go/TypeScript. See [docs/language-roadmap.md](docs/language-roadmap.md).
- [ ] GUIs per [docs/gui-roadmap.md](docs/gui-roadmap.md): node wizard, gateway config editor, fleet view.

## P4 — Operations and scale
- [ ] Prometheus metrics, OpenTelemetry tracing, structured logs; latency work per [docs/latency-roadmap.md](docs/latency-roadmap.md).
- [ ] Checkpoint/recovery, WAN-aware scheduling, tensor/hybrid parallelism.
- [ ] Trust domains, reputation, abuse reporting, quotas.
- [ ] Decide on Ollama fork (ADR-014) after gap analysis.

## Definition of done (first public release)
All items in [docs/production-readiness.md](docs/production-readiness.md) are ✅.

## Contributing
Pick an item, branch, add tests, update docs and the traceability matrix, open a PR ([CONTRIBUTING.md](CONTRIBUTING.md)). Good first issues: P0 license/CI scans, docs fixes, unit tests. Next: P2 API endpoints. Advanced: real inference, Rust ports.
