# Changelog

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
