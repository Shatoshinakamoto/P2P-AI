# Security log

## 2026-11-12 — Rust gateway: slow-header and slow-handshake timeouts
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-400 (slowloris-style resource exhaustion); no CVE assigned
- **Severity:** not scored (hardening; a remote client could hold connections and tasks open without limit)
- **Affected:** Rust gateway `src/server.rs` (`serve`), `Cargo.toml` (direct `hyper-util` dependency, already locked)
- **What changed:** before, hyper had no timer, so its header-read timeout was never enforced. The plain listener
  (`axum::serve`) and the TLS listener (axum-server) accepted a client that sent headers forever. Both listeners now
  run on axum-server with a `TokioTimer` and a 10 s `header_read_timeout`. The TLS acceptor has a 10 s handshake
  timeout. Graceful shutdown is unchanged (30 s).
- **Why it is secure now:** a client must finish its request headers within 10 s and its TLS handshake within
  10 s, as in the Go and TypeScript gateways (CWE-400, NIST SC-5).
- **Verification:** `cargo test` passes all suites, including the new `slow_request_headers_are_cut_off` and
  `stalled_tls_handshake_is_cut_off`. A mutation check without the limit on the plain listener fails the slow-header
  test. `cargo clippy` reports nothing in the changed code. `cargo audit` is not installed in this environment and
  was not run. The only lock change is `hyper-util` (0.1.21, already in the build) listed as a direct dependency.

## 2026-11-01 — Native TLS and public plaintext bind hardening
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-319; no CVE assigned
- **Severity:** N/A (hardening change; no CVSS/EPSS assessment; KEV not checked)
- **Affected:** Go, Python, TypeScript, and Rust gateway listeners; `SPEC.md`
- **What changed:** added native TLS 1.2+ support in Rust; required complete certificate/key pairs in all implementations; rejected public plaintext binds by default with an explicit development-only override; added TLS negotiation and invalid-configuration tests.
- **Why it is secure now:** TLS protects client-to-gateway transport (NIST SP 800-53 SC-8; NIST SP 800-52r2). Fail-closed bind policy reduces accidental cleartext exposure (CWE-319). Node enrollment remains token-based; mTLS is not enabled.
- **Verification:** Go `go test -race ./...` and `go vet ./...` passed; Python unittest passed (28 tests, 1 skipped); TypeScript build/tests passed (20 tests) and `npm audit` reported 0 vulnerabilities; Rust `cargo test` passed (18 tests), `cargo clippy --all-targets --all-features` exited successfully with existing warnings, and `cargo audit` found no advisories in 192 locked dependencies. `cargo fmt --check` reports pre-existing formatting drift in Rust source files.
- **Dependency note:** Rust adds `axum-server` 0.8.0 with rustls; the current locked dependency scan found no advisories.

## 2026-05-01 — Gateway hardening baseline
- **Type:** hardening
- **CVE / CWE / advisory:** none; CWE-307, CWE-770, CWE-918, CWE-345, CWE-208
- **Severity:** n/a (new code); KEV: no
- **Affected:** all four gateway implementations
- **What changed:** hashed keys, lockout, rate limits, SSRF guard, signed node requests, body caps, untrusted-notes containment.
- **Why it is secure now:** controls listed in LATENCY-SECURITY.md; formal compliance needs assessment.
- **Verification:** Python 25, TypeScript 18, Go 17 (-race), Rust 16 tests pass; `npm audit` reports 0 vulnerabilities.

## 2026-05-01 — Accepted risk: Rust has no native TLS
- **Type:** accepted risk
- **CVE / CWE / advisory:** CWE-319 if deployed without a proxy
- **Severity:** medium if exposed directly
- **Affected:** Rust gateway
- **What changed:** `TLS_CERT/KEY` rejected at startup with a clear error; docs require a reverse proxy.
- **Why it is secure now:** fail-closed config; proxy terminates TLS and enforces header timeouts.
- **Verification:** `config_validation` test.
- **Status:** Resolved by the 2026-11-01 native TLS hardening entry above.
