# Security Log

## 2026-11-01 — Hardened dev/integration container stack
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-798, CWE-1188 (no default credentials); no CVE
- **Severity:** N/A (new dev tooling)
- **Affected:** `deploy/*`, `.dockerignore`
- **What changed:** compose requires env-supplied secrets (fail closed); non-root, cap_drop ALL, no-new-privileges, read-only rootfs; loopback-only published port; node receives only the bridge public key.
- **Why it is secure now:** no baked/default secrets; least privilege per CIS Docker. Accepted risk (DEV ONLY): plaintext HTTP inside the compose network; images not digest-pinned.
- **Verification:** `docker compose -f deploy/compose.yml config` fails without secrets; `up --build --wait` + `--profile test run --rm smoke` 6/6 pass locally. Dependency CVE scan not performed (run `trivy image p2p-ai/gateway:dev`).

## 2026-11-01 — GPU probing hardening (vendor-neutral detection)
- **Type:** hardening
- **CVE / CWE / advisory:** none; CWE-78 (command injection), CWE-400 (resource exhaustion)
- **Severity:** n/a; no new dependencies; no live CVE scan
- **Affected:** node GPU detection in all 5 languages; NodeBridge registration
- **What changed:** external tools (nvidia-smi, rocm-smi, PowerShell Get-CimInstance) run with fixed argv, no shell, 5 s timeout (Rust: no timeout, documented), bounded output (C++ 1 MiB); parsed output is length-limited; bridge truncates accelerator strings (32/16/64/64 chars). `P2P_NODE_GPU_PROBE=0` disables probing.
- **Why it is secure now:** no untrusted input reaches a command line (CWE-78); vendor is informational and never used for authorization or tiering.
- **Verification:** mocked-output unit tests in each language, bridge pytest 15 pass.

## 2026-11-01 — NodeBridge added (hardening notes + accepted risks)
- **Type:** hardening / accepted risk
- **CVE / CWE / advisory:** none; CWE-294 (replay), CWE-306 (missing auth), CWE-319 (cleartext)
- **Severity:** n/a (new component); no live CVE scan performed in this session
- **Affected:** `P2P-AI-Gateways/NodeBridge`
- **What changed:** gateway→bridge calls verified by HMAC with timestamp window and nonce replay cache (when `BRIDGE_SIGNING_KEY` set); node identity by Ed25519 proof; commands sent to nodes are Ed25519-signed; enroll token ≥16 chars; optional peer allow-list and node cap.
- **Why it is secure now:** replay/forgery of gateway calls and node commands is rejected (NIST SC-8, IA-3, ASVS V2/V13).
- **Accepted risks:** bridge has no TLS (use reverse proxy; INSECURE for untrusted networks), no per-IP hello rate limit, in-memory single-process state; mTLS unverified; Rust gateway/C++ node lack native TLS.
- **Verification:** e2e matrix 20/20 incl. 401/403, 429 checks; run `pip-audit`, `npm audit`, `cargo audit`, `govulncheck` (not run).
