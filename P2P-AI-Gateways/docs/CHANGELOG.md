# Changelog

## 2026-11-14
### Added
- Go gateway: toolkit `dc-upstream` 0.1.0 (`dc_read_file`, `dc_list_directory`, `dc_get_file_info`, `dc_search`), the real
  Desktop Commander server's read tools on runners of the opt-in `desktop-commander-debian12` image; sandbox tools can
  now require a program in the runner's record (`needTool`). See `docs/features/desktop-commander-upstream.md` in the repository root.

## 2026-11-12
### Added
- Go gateway: workspace tool `test_matrix` (toolkit `exec-sandbox` 0.3.0), the project's tests on every Linux
  environment of the network, one result per environment. See `docs/features/test-matrix.md` in the repository root.
- Go gateway: `GATEWAY_REDIS_MODE=single|sentinel|cluster` for the shared replica state; `scripts/redis_modes_e2e.sh`. See `docs/features/gateway-shared-state.md`.
- Go gateway: the probe job checks a runner that claims Windows with a PowerShell step (`Win32NT` and the
  architecture) instead of `uname`. See `docs/features/probe-jobs.md` in the repository root.
- Go gateway: `POST /v1/projects/{id}/workspace/sync` takes `{"os": "windows"}` (a copy on a confirmed Windows
  runner, where only `run_command` and the process tools run; bundles skip the rest with `not_on_windows`).
- Go gateway: Windows builds of `os_info`, `packages_list`, `disk_usage`, `processes` and `toolchains` (toolkit
  `os-linux` 0.2.0): one fixed PowerShell script each on a Windows copy; the filter travels in the environment.
  (The Windows runner's job helper now passes that environment on: P2P-AI-Nodes `confine_windows.go`.)
- Go gateway: `POST /v1/agents/runs` takes `"os"` (`linux` or `windows`); the run starts only on a copy of that
  system, otherwise 409 `copy_os_mismatch`. `"os": "macos"` runs on the Linux copy as a labelled baseline (system
  note, event `run.os_baseline`, run view `os_baseline`).
- Go gateway: toolkit `os-windows` 0.1.0, `services_status` and `event_log_tail` (Windows copies only; elsewhere
  refused, hidden and skipped by bundles with `windows_only`).
### Changed
- Go gateway: `POST /v1/runs` without an OS in `requirements` and project copies never go to a Windows runner; runs
  that ask for `{"os": "windows"}` go only to a Windows runner whose probe passed.

### Fixed
- Go gateway: `skip_verify` in `GATEWAY_REDIS_URL` is refused (TLS certificate checks stay on).
- Rust gateway: 10 s header-read and TLS handshake timeouts on both listeners (`src/server.rs`); see `TLS.md`.

## 2026-11-08
### Added
- Go gateway: admin GUI with cluster map, live jobs, node approvals and a config wizard with presets; `GET /v1/admin/jobs`, `GET /v1/admin/config/schema`, `POST /v1/admin/config/validate`. See `docs/features/gateway-admin-gui.md` in the repository root.
### Changed
- Go gateway: deny-by-default admin guard on every `/v1/admin/*` path; admin page CSP `default-src 'none'`, CSS in `/admin/app.css`, admin key in page memory only.

## 2026-11-01
### Added
- Native TLS 1.2+ for all gateway implementations, TLS negotiation/configuration tests, and TLS deployment guidance.
### Changed
- Reject non-loopback plaintext listeners by default; add an explicit development-only HTTP override and document token-based node enrollment.

## 2026-05-01
### Added
- Language-neutral `SPEC.md`; complete gateway implementations in Python, TypeScript, Go and Rust with tests, READMEs, admin GUI and `.env.example`.
- Universal README with parity matrix; GUI plan; latency/security doc.
### Removed
- Placeholder skeletons (`src/gateway.py`, `cmd/worker`).
