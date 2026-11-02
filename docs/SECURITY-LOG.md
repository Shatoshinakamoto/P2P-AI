# Security Log

## 2026-11-02 — mTLS I/O length clamp
- **Type:** hardening
- **CVE / CWE / advisory:** none; CWE-190 (integer overflow or wraparound), CWE-681 (incorrect numeric conversion)
- **Severity:** n/a (pre-release; current callers pass small buffers, so not reachable today)
- **Affected:** `distributed-ai-model-network/runtime/src/mtls_transport.cpp` (`MtlsTransport::send`, `MtlsTransport::recv`)
- **What changed:** buffer lengths are clamped to `INT_MAX` before conversion to OpenSSL's `int` length; `send` already loops over partial writes and callers of `recv` already handle short reads.
- **Why it is secure now:** a length above 2 GiB can no longer wrap into a negative or truncated length passed to OpenSSL (NIST SI-10, CWE-190).
- **Verification:** `g++ -std=c++20 -Wall -Wextra -Wpedantic -Werror -DHAVE_OPENSSL -c runtime/src/mtls_transport.cpp` OK; runtime CTest via CMake (see PR). No new dependencies.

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

## 2026-11-01 — Release-gate dependency scans (live, local run)
- **Type:** CVE remediation + accepted risk
- **CVE / CWE / advisory:** GHSA-6g55-p6wh-862q / GHSA-qx2v-qp2m-jg93 (postcss 8.5.8); GO-2026-6603..6613, 6607, 6608, 6809 (Go stdlib, local toolchain go1.27.0)
- **Severity:** postcss high (dev/build-time only; `npm audit --omit=dev` = 0); Go stdlib: fixed in go1.27.2/1.27.3 (EPSS/KEV not checked)
- **Affected:** `p2p-ai-model-network/web` devDependency postcss; Go gateway/node built with go1.27.0
- **What changed:** postcss pinned 8.5.8 -> 8.5.32 (lockfile updated). The Zod advisory from the PR #8 merge is not reported by `npm audit` against zod 4.6.7 on this date; the one high finding was postcss. Remaining 16 moderate findings are the eslint/minimatch dev-tool chain (fix needs a breaking eslint downgrade) — accepted, dev-only. Next's nested postcss 8.5.23 is not flagged.
- **Why it is secure now:** high finding cleared; production dependency tree has 0 advisories.
- **Verification:** `npm audit` (1 high -> 0 high, 16 moderate), `npm audit --omit=dev` 0; `cargo audit` Gateways/Rust (192 crates) and Nodes/Rust (110 crates): no vulnerabilities; `pip-audit` on the three requirements.txt: none; `govulncheck`: worker none called; Gateways/Go and Nodes/Go call 10 Go stdlib vulns **on go1.27.0** -> build with go >= 1.27.3 (CI uses `1.27.x`, resolves to latest). osv-scanner, gitleaks, trivy, syft not installed locally; not run.
