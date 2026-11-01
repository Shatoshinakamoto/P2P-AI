# Security log

## 2026-11-01 — Initial hardened node implementations
- **Type:** hardening
- **CVE / CWE / advisory:** none; CWE-345, 294, 862, 400, 409, 494, 209, 668 addressed
- **Severity:** n/a
- **Affected:** all of P2P-AI-Nodes
- **What changed:** signed-command verification, default-deny policy, caps, loopback status, capped decompression.
- **Why it is secure now:** see [SECURITY.md](SECURITY.md).
- **Verification:** per-language test suites (see root README).

## 2026-11-01 — Accepted risks
- **Type:** accepted risk
- Rust/C++ lack mTLS and pinning (config rejects `tls.*`); C++ is plain HTTP (sidecar required); C++ key file permissions unrestricted.

## Dependency pins and CVE check status
No live CVE scan was run. C++: json 3.11.3, httplib 0.18.3, zlib 1.3.1, Monocypher 4.0.2 (SHA-256-pinned in `CPP/CMakeLists.txt`). Rust: `Cargo.lock`. TypeScript: `package-lock.json`. Run:
`cargo audit` (Rust), `govulncheck ./...` (Go), `npm audit` (TS), `pip-audit -r requirements.txt` (Py), `osv-scanner -r .` (all).
