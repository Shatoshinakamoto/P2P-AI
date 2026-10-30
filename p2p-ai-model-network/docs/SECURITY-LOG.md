# Security Log
## 2026-10-28 -- Typed-command-only worker surface
- **Type:** hardening | **CVE/CWE:** none; CWE-77/78, CWE-770 | **Severity:** n/a (pre-release)
- **Affected:** protocol/proto/p2p/v1/control.proto, worker/internal/policy
- **What changed:** closed set of commands; unknown ops denied; digest-only model identity; local caps.
- **Why it is secure now:** worker enforces policy independent of gateway (ADR-006). Not a compliance claim.
- **Verification:** NOT YET RUN -- Go toolchain unavailable in authoring sandbox. Run `go test ./...` in worker/.
## 2026-10-28 -- Accepted risks (open)
- **Type:** accepted risk -- no transport security, signature verification, or replay cache implemented yet in Project B.
