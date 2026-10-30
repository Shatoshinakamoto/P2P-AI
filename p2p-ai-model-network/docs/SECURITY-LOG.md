# Security Log
## 2026-10-28 -- Typed-command-only worker surface
- **Type:** hardening | **CVE/CWE:** none; CWE-77/78, CWE-770 | **Severity:** n/a (pre-release)
- **Affected:** protocol/proto/p2p/v1/control.proto, worker/internal/policy
- **What changed:** closed set of commands; unknown ops denied; digest-only model identity; local caps.
- **Why it is secure now:** worker enforces policy independent of gateway (ADR-006). Not a compliance claim.
- **Verification:** NOT YET RUN -- Go toolchain unavailable in authoring sandbox. Run `go test ./...` in worker/.
## 2026-10-28 -- Accepted risks (open)
- **Type:** accepted risk -- no transport security, signature verification, or replay cache implemented yet in Project B.

## 2026-10-30 -- Web platform hardening + Next.js upgrade
- **Type:** hardening / CVE remediation | **CVE/CWE:** Next.js advisories (npm audit: critical, GHSA-6gpp-xcg3-4w24 and others), CWE-352/862/770/916
- **Severity:** critical before upgrade; KEV/EPSS not checked
- **Affected:** p2p-ai-model-network/web
- **What changed:** upgraded next to 16.4.3 (npm audit critical cleared); CSRF, RBAC, rate limits, headers, hashed tokens.
- **Accepted risk:** zod 3.x GHSA-mrhx-c7xc-m3w5 (memory exhaustion, high); mitigated by 1 MiB body limit; upgrade to zod 4 pending.
- **Verification:** npm audit --omit=dev (1 high remaining), 13 Playwright + 11 vitest pass.
