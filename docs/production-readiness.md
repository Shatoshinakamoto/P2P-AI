# Production Readiness Checklist

Passing tests is not the same as a deployable public service. Current state: **not production ready**. The gaps that block a public launch are listed under [Known blockers](#known-blockers).

Last reviewed 2026-11-12, against `main` at 1e01729e plus the branches for the load test, SAST and the PC setup check named below. Since 2026-11-02 **GitHub Actions has been off** (minutes used up): every test listed here ran by hand in a cloud container or on the maintainer's Windows PC, and each run is archived in [HistoryTest](../HistoryTest/README.md).

## Evidence

- **CI on GitHub** (`.github/workflows/ci-cd.yml`): last fully green on 2026-11-02 (after PR #22). It has not run since. The jobs are:
  - one per language: `go`, `rust`, `cpp`, `typescript`, `python`, `web`, plus `protocol`;
  - `test-all` on Windows and Ubuntu;
  - scanning: `security-scans`, `secret-scan` and, from 2026-11-12, `sast` (Bandit, gosec, Semgrep with a reviewed baseline, [commands/sast-gate.md](commands/sast-gate.md));
  - `scripts` (script and compose validation);
  - stacks: `component-stack` and `compose-smoke`;
  - `build-images` (publishes to GHCR from `main`).

  While it is off, [manual-test-procedure.md](manual-test-procedure.md) maps every job to the command that replaces it.
- **Test history:** 199 runs archived up to 2026-11-12 06:07 UTC (175 pass, 17 partial, 6 fail, 1 invalid); 156 in a cloud Linux container, 43 on the maintainer's Windows PC. The runs added later on 2026-11-12 are linked below.
- **Unit and integration tests:** all 4 gateways, all 5 nodes, the C++ runtime, the web app. Reproduce with `scripts/test-all.sh` or `scripts\test-all.ps1`.
- **Load test** (2026-11-12, Windows PC, Docker Desktop, [commands/load-test.md](commands/load-test.md)): the first run found that full nodes were quarantined under load (90 % errors). After the fix the same load passes with 0 errors and clean 503 load shedding. A one-hour soak at 1.5 requests a second answered 5,400 of 5,400 with p95 under 1 s in every 5-minute window and no memory growth.
- **Windows node setup** (2026-11-12, [commands/setup-ps1-pc-check.md](commands/setup-ps1-pc-check.md)): `setup.ps1` in PowerShell 5.1 and 7 against a TLS gateway on the same PC, 65 of 65, single node and three OSes with the host Ollama. It found and fixed two faults (a node advertising the owner's own host models; multi-OS with the host Ollama refused by Compose).
- **Docker runs on the PC:** all five node images against real Ollama (2026-11-07, 189/0 each); the negative and restart suites with all five images (2026-11-09).
- **Per-requirement evidence:** [REQUIREMENTS_TRACEABILITY.md](REQUIREMENTS_TRACEABILITY.md).

## Checklist

| Area | Required before public launch | State |
|---|---|---|
| Build | All components compile in CI on clean machines | 🟡 they did on 2026-11-02, the last CI run. Since then builds are checked by hand (cloud container and Windows PC). |
| Tests | Unit, integration, e2e, load, soak, 2-machine distributed test | 🟡 unit and integration tests for every component; Docker stack suites; a load test and a one-hour soak on one PC (2026-11-12); chaos runs (node crash, backend crash, gateway restart) with Go nodes, each recovered (2026-11-14); backend-crash runs with every node language after the backend breaker, worst request 3.4 to 4.4 s, and 1.4 to 2.4 s with the integration stack's DNS bound; a network partition of a node, given up on in about 6 s, and a slow, lossy link to a node (2026-11-15). Missing: a 24 h soak, any test across two machines or a WAN. |
| AuthN/Z | Strong password hashing, server-side sessions, API keys, real roles, MFA | 🟡 **Web:** Argon2id (PBKDF2 for FIPS, scrypt fallback), opaque HttpOnly sessions, CSRF, roles in the database, TOTP two-factor with recovery codes and `MFA_REQUIRE_ADMIN`, per-user gateway keys (2026-11-08). **Gateways:** hash-only API keys, owner-only atomic key store. Missing: the web app still holds the gateway admin key to issue user keys (a role limited to user keys is a `TODO(security)`). |
| Limits | Fail-closed rate limits, caps, per-IP flood control, graceful overload | 🟡 per-key and per-IP rate limits, lockout, monthly and concurrency caps in every gateway; the Go gateway shares them across replicas through Redis. Since 2026-11-12 a full node is failed over, not quarantined, and an overloaded model answers 503 with `Retry-After`. The gateway does not yet know a node's own job and rate limits. |
| Transport | TLS on gateway, mTLS control plane, TLS pin | 🟡 native TLS (1.2 minimum) in all 4 gateways; CA files and pins in the nodes, and mTLS and a pin in the Rust node (2026-11-08). The C++ node uses plain HTTP on Windows (use a TLS sidecar). No run with real certificates over a WAN. |
| Enrolment | Signed registration + version negotiation | 🟡 enrollment token, Ed25519 identity proof and signed commands; admin approval with approved limits (Go gateway). The Python, TypeScript and Rust gateways still rely on NodeBridge. No protocol version negotiation; hardware claims are not attested. |
| Inference | Real backend, sharded 4th cluster | 🟡 inference is delegated to Ollama (on Windows the AMD GPU through the host Ollama and `ollama-guard`). Sharded inference: signed plans and head/tail binaries exist, not routed, no GPU backend, never run on two machines. |
| API | OpenAI-compatible + tool-call surface; Ollama subset | 🟡 implemented in all 4 gateways. The Go gateway also serves `/v1/embeddings`, `/api/show`, `/api/ps`, `/api/embed*` and an admin `/api/pull` (2026-11-08); attached nodes of all five languages answer embeddings since 2026-11-12 (`embed`, NODE-SPEC 3.2); and `/api/show` on attached nodes, not yet. |
| Ops | Metrics, tracing, structured logs, health, backups | 🟡 health everywhere; Prometheus metrics in all 4 gateways; structured logs with request ids in all 4 gateways (Go 2026-11-08, Python 2026-11-10, TypeScript and Rust 2026-11-11); scripted, checksummed backups. Missing: tracing, structured logs in the nodes and the web app, encryption of stored backups, tested runbooks. |
| Supply chain | SBOM, pinned deps, vulnerability scans, SAST, LICENSE | 🟡 Apache-2.0; lockfiles; CycloneDX SBOM; dependency audits; gitleaks; trivy; Actions pinned by SHA; images pinned by digest; hash-locked Python in images; cosign signing built (no release published yet); SAST job with a reviewed baseline (2026-11-12). Missing: a signed release in a registry, SLSA provenance, cosign verification of scanner downloads. Per-dependency licence review done 2026-11-17 ([files/dependency-licences.md](files/dependency-licences.md)). |
| Containers | Compose stack verified | 🟡 Windows 11 / Docker Desktop: every node image, the negative, restart and load suites. Cloud container (Linux Docker Engine inside a sandbox): the stacks and stage 1 of the two-host TLS test. Not yet on a dedicated Linux host. Containers run non-root with no capabilities; the gateway has a read-only root filesystem. |
| Docs | Tutorials, API, build, security | ✅ the docs set, maintained per change, with CHANGELOG, SECURITY-LOG and HistoryTest. A developer API reference for every route ([docs/api/](api/README.md)) is checked against the source by `scripts/check_api_docs.py` (2026-11-12). Weak spot: the root files `STATUS.md` and `NEXT_TODO.md` are out of date (the stale `FINAL_SUMMARY.md` was removed on 2026-11-12). |

## Known blockers

- **CI is off** (no Actions minutes since 2026-11-02). Every result is a manual run; buy minutes or add a self-hosted runner.
- **Secrets in git history:** dev secrets committed in the root `.env` (commit 3a6d2fd) must be rotated; the file is untracked since 2026-11-07 but stays in history.
- **No multi-machine evidence:** no two-host run over a LAN or WAN (stages 2 and 3 of [testing/two-host-tls-test-plan.md](testing/two-host-tls-test-plan.md)), no live discovery with public gateways, no two-machine sharded inference.
- **No Linux host run:** the stacks have not run on a dedicated Linux Docker Engine host, nor with GPU passthrough (AMD ROCm or NVIDIA) on Linux.
- **Scale:** a 24 h soak, network-fault tests and gateway replicas with attached nodes (replicas phases 1 and 2) are open; tracing is missing.
- Sharded inference is not in the live request path, and the runtime has no GPU backend. AMD, Intel and Apple GPU detection in the runtime is tested with mocks only.
- The C++ node uses plain HTTP on Windows.
- A node's hardware is a claim; there is no hardware attestation.
- No signed release has been published to a registry, and the signing keys are files on disk, not in a KMS or HSM.
- Formal compliance: the code follows STIG, FIPS 140-3 and NIST 800-53 practices, but no assessment was done and there are no FIPS builds. Formal compliance needs an outside assessment.

Full prioritized plan: [MASTER-TODO.md](MASTER-TODO.md) and [../NEXT_TODO.md](../NEXT_TODO.md) (release gates G0 to G9).

## History
- **2026-11-12:** page refreshed: CI marked off since 2026-11-02; blockers fixed since then removed (MFA, Argon2id, per-user web keys, metrics and structured logs in all gateways, Rust node TLS options). Load test, one-hour soak and SAST added; the load test found and fixed node quarantine under load.
- **2026-11-07:** `main` repaired (PR #37, merged 2026-11-08 01:58 UTC). First passing real-Ollama Docker run on Windows (201/0). The Go gateway gained built-in node attachment. All open goals collected in [MASTER-TODO.md](MASTER-TODO.md).
- **2026-11-02:**
  - CI ran fully green on GitHub for the first time.
  - Licence chosen: Apache-2.0.
  - Supply-chain scanning made blocking.
  - Runtime mTLS verified on Linux, and a tail-stage worker added.
  - The Go gateway shares state across replicas.
  - The root compose stack was corrected (unused PostgreSQL removed, gateway keys persisted) and given a CI smoke test.
- **2026-11-01 (audit pass 3, `main` @ `4afc793`):** code built, tested and run end-to-end on one Windows host only. No GitHub CI, Linux, Docker or multi-machine run was recorded.
