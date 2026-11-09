# Feature: ExecutionPlan authorization (`execution_plan.hpp`)
1. **Overview** -- A worker must not trust the gateway blindly (ADR-006). `authorize_plan()` decides whether this worker may run its stage.
2. **How it works** -- structure check -> trusted gateway -> TTL/skew/expiry -> signature over `canonical_bytes()` -> digest allowlist -> assignment/device -> replay cache. Returns this worker's `StageAssignment`.
3. **How it is secure** -- deny by default (NIST AC-3), tamper detection via signature (CWE-345), domain-separated canonical bytes (CWE-347), bounded replay cache (CWE-294/770), digest not name (ADR-005). Not a compliance claim.
4. **How to use** -- build `WorkerPolicy`, supply a real `SignatureVerifier`, call `authorize_plan(plan, policy, verifier, cache, now)`; on success pass the assignment to `StageRunner::prepare`.
5. **Dependencies** -- none (C++20 stdlib). CVE check: no third-party code.
6. **Limitations** -- only `DenyAllVerifier` ships; real Ed25519 verifier required before use. Clock skew relies on NTP.
7. **Troubleshooting** -- `BadSignature` after edits: re-sign (canonical bytes changed). `PlanReplay`: use a fresh nonce/plan_id.
