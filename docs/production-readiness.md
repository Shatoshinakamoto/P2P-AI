# Production Readiness Checklist

Passing tests is not the same as a deployable public service. Current state: **not production ready**. The gaps that block a public launch are listed under [Known blockers](#known-blockers).

Last reviewed 2026-11-02. It describes `main` plus the changes merged with it on that date. Since then, every component builds and tests on clean GitHub runners (Ubuntu and Windows). Two container stacks are started and smoke-tested in CI, and every image is scanned before it is published.

## Evidence

- **CI on GitHub** (`.github/workflows/ci-cd.yml`): `main` first ran fully green on 2026-11-02 (after PR #22). The jobs are:
  - one per language: `go`, `rust`, `cpp`, `typescript`, `python`, `web`;
  - `test-all` on Windows and Ubuntu;
  - scanning: `security-scans`, `secret-scan`;
  - `scripts` (script and compose validation);
  - stacks: `component-stack` (the `deploy/` stack: gateway with built-in node attachment, one node and a mock Ollama; NodeBridge until 2026-11-07) and `compose-smoke` (the root stack: real Ollama, gateway and web, added 2026-11-02, first run pending);
  - `build-images` (publishes to GHCR from `main`).
- **Unit and integration tests:**
  - all 4 gateways;
  - all 5 nodes;
  - the C++ runtime (11 ctest suites, including the `mtls_loopback` real TLS 1.3 handshakes);
  - the web app (vitest and `next build`).

  Reproduce with `scripts/test-all.sh` or `scripts\test-all.ps1`. Earlier per-host results: [STATUS.md](../STATUS.md).
- **Live end-to-end on one Windows host with Ollama** (2026-11-01): `scripts\e2e-matrix.ps1` passed 20/20 gateway and node combinations. `scripts\e2e-tiers.ps1` passed 14/14 tier checks per gateway, and Playwright passed 3/3.
- **Per-requirement evidence:** [REQUIREMENTS_TRACEABILITY.md](REQUIREMENTS_TRACEABILITY.md).

## Checklist

| Area | Required before public launch | State |
|---|---|---|
| Build | All components compile in CI on clean machines | ✅ every component builds in GitHub Actions on Ubuntu, and `test-all` also runs on Windows. The legacy `p2p-ai-model-network/gateway`, which never compiled, was removed on 2026-11-08 (R-063). |
| Tests | Unit, integration, e2e, 2-machine distributed test | 🟡 unit and integration tests in CI; two container stacks smoke-tested in CI; live e2e recorded on one host. No 2-machine, load or soak test. |
| AuthN/Z | Strong password hashing, server-side sessions, API keys, real roles | 🟡 **Web:** scrypt, opaque HttpOnly sessions, CSRF, roles in the database, no default accounts, registration closed by default. **Gateways:** hash-only API keys; the Go gateway's key store is written owner-only and atomically, and the gateway refuses to start on a damaged key file. Missing: MFA, an Argon2id evaluation, and per-user keys in the web's gateway mode (it uses one service key). |
| Limits | Fail-closed rate limits, caps, per-IP flood control | 🟡 per-key and per-IP rate limits, auth-failure lockout, monthly caps and concurrency caps in every gateway. The Go gateway shares rate limits, usage, keys and per-key concurrency across replicas through Redis, and fails closed when Redis is down. The Python, TypeScript and Rust gateways and the web app keep limits per process. |
| Transport | TLS on gateway, mTLS control plane, TLS pin | 🟡 native TLS (1.2 minimum) in all 4 gateways, with unit tests on a test-only certificate. The C++ node has https, mTLS and pinning (7 TLS tests in CI) on Linux and macOS, but uses plain HTTP on Windows. The runtime has mTLS with certificate-to-plan identity binding (`mtls_loopback`, Linux CI). No run with real certificates over a WAN is recorded. |
| Enrolment | Signed registration + version negotiation | 🟡 HMAC register and heartbeat, and Ed25519 signed commands (NODE-SPEC). The Go gateway now accepts nodes directly on its own node port with an enrollment token and Ed25519 auth (2026-11-07, unit and local tests; no Docker run yet). The other three gateways still use NodeBridge, a single process. No protocol version negotiation. A node's hardware claims are not verified. |
| Inference | Real backend (llama.cpp with CUDA/ROCm/Vulkan/Metal), sharded 4th cluster | 🟡 inference is delegated to Ollama. Sharded inference has a two-stage protocol over mTLS and a tail-stage worker binary (`p2p_stage_worker`). The Go gateway can sign execution plans for it (`POST /v1/admin/plans`, checked against the C++ verifier) and a head binary (`p2p_stage_head`) runs them against the tail worker, but routing does not use it yet, it has not run on two machines (R-007), and the runtime has no GPU backend. |
| API | OpenAI-compatible + tool-call surface; Ollama subset | 🟡 implemented and e2e-verified in all 4 gateways. Missing: `/v1/embeddings`, `/api/show`, `/api/pull`, `/api/embed*`, `/api/ps`. |
| Ops | Metrics, tracing, structured logs, health, backups | 🟡 health endpoints everywhere. The Go gateway publishes Prometheus metrics (requests, errors, latency, load, nodes, authentication failures) behind its own token. The Go gateway writes a per-request access log with request ids, optionally as JSON; the other gateways, the nodes and the web app log plain text. Backups and restores of the compose volumes are scripted and checksummed (`scripts/backup.py`, docs/commands/backup.md); encryption of the stored backups is left to the storage. Missing: tracing, structured logs outside the Go gateway, and metrics in the other gateways and the web app. |
| Supply chain | SBOM, pinned deps, vulnerability scans, LICENSE | 🟡 Apache-2.0 LICENSE and NOTICE; lockfiles; a CycloneDX SBOM; dependency audits; gitleaks over the full history; trivy over images and Dockerfiles; Actions pinned by commit SHA; base images pinned by digest; image Python dependencies hash-locked; Dependabot. Missing: cosign verification of the scanner downloads (they are SHA-256 pinned), and a per-dependency licence review. |
| Containers | Compose stack verified | 🟡 `deploy/` stack started and smoke-tested in CI. The root stack's real-Ollama P2P run passed on Windows 11 / Docker Desktop (2026-11-07, 201/0, Python node); not yet on Linux, not with the other node languages. The root `docker-compose.yml` stack has a CI smoke job (`compose-smoke`, 23 checks) that has not run on GitHub (Actions minutes used up). All five images are trivy-scanned in CI. The gateway, web and runtime-test images are published to GHCR from `main`, after a second scan. Containers run as non-root with no capabilities; the gateway has a read-only root filesystem. |
| Docs | Tutorials, API, build, security | ✅ this docs set, including DEPLOYMENT.md, per-command and per-configuration pages, CHANGELOG and SECURITY-LOG |

## Known blockers

- Sharded inference is not bridged into the live request path (R-007), and there is no 2-machine test.
- The runtime has no llama.cpp or GPU backends. AMD, Intel and Apple GPU detection is verified with mocks only (R-067).
- No load or soak testing, and no tracing. All four gateways publish Prometheus metrics ([features/gateway-metrics.md](features/gateway-metrics.md)).
- The C++ node uses plain HTTP on Windows (use a TLS sidecar). Every node now creates its identity key file owner-only (NODE-SPEC 2.1, [features/node-key-file.md](features/node-key-file.md)); the Windows paths of the Go, Rust, Python and TypeScript nodes still need their run on a Windows PC.
- The web app moved to `P2P-AI-Web/TypeScript/` and the C++ runtime to `P2P-AI-Distributed/CPP/` on 2026-11-08 (R-063). Still in a legacy folder: `p2p-ai-model-network/{protocol,cli,database}`.
- The web uses one gateway service key instead of per-user keys, and has no MFA.
- A node's hardware is a claim. The Go gateway can require admin approval and cap claims at the approved limits (`GATEWAY_NODE_REQUIRE_APPROVAL`, off by default, [features/node-approval.md](features/node-approval.md)); there is no hardware attestation.
- No Linux Docker run. All five node images were run on Windows 11 / Docker Desktop (2026-11-07).

Full prioritized plan: [../NEXT_TODO.md](../NEXT_TODO.md).

## History
- **2026-11-07:** `main` repaired (PR #37, merged 2026-11-08 01:58 UTC). First passing real-Ollama Docker run on Windows (201/0). The Go gateway gained built-in node attachment. All open goals collected in [MASTER-TODO.md](MASTER-TODO.md).
- **2026-11-02:**
  - CI ran fully green on GitHub for the first time.
  - Licence chosen: Apache-2.0.
  - Supply-chain scanning made blocking.
  - Runtime mTLS verified on Linux, and a tail-stage worker added.
  - The Go gateway shares state across replicas.
  - The root compose stack was corrected (unused PostgreSQL removed, gateway keys persisted) and given a CI smoke test.
- **2026-11-01 (audit pass 3, `main` @ `4afc793`):** code built, tested and run end-to-end on one Windows host only. No GitHub CI, Linux, Docker or multi-machine run was recorded.
