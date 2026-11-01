# Security Log

## 2026-11-01 — NodeBridge added (hardening notes + accepted risks)
- **Type:** hardening / accepted risk
- **CVE / CWE / advisory:** none; CWE-294 (replay), CWE-306 (missing auth), CWE-319 (cleartext)
- **Severity:** n/a (new component); no live CVE scan performed in this session
- **Affected:** `P2P-AI-Gateways/NodeBridge`
- **What changed:** gateway→bridge calls verified by HMAC with timestamp window and nonce replay cache (when `BRIDGE_SIGNING_KEY` set); node identity by Ed25519 proof; commands sent to nodes are Ed25519-signed; enroll token ≥16 chars; optional peer allow-list and node cap.
- **Why it is secure now:** replay/forgery of gateway calls and node commands is rejected (NIST SC-8, IA-3, ASVS V2/V13).
- **Accepted risks:** bridge has no TLS (use reverse proxy; INSECURE for untrusted networks), no per-IP hello rate limit, in-memory single-process state; mTLS unverified; Rust gateway/C++ node lack native TLS.
- **Verification:** e2e matrix 20/20 incl. 401/403, 429 checks; run `pip-audit`, `npm audit`, `cargo audit`, `govulncheck` (not run).
