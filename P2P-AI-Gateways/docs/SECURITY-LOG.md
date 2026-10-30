# Security log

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
