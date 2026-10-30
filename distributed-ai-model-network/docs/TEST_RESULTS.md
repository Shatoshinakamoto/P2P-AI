# Test Results -- v0.1.0 (2026-10-28, g++ 13.3, Ubuntu 24.04)
- `make test`: PASS, 66 checks (framing, tensors, plan authorization incl. tamper/replay/expiry/allowlist, planner, session, pipeline).
- `make smoke`: PASS -- 80-layer plan splits 0..39 / 40..79 across two 24 GiB devices; two-stage output == single-backend output.
- ASan + UBSan build: clean.
- Scope: in-process only. No sockets, no GPU, no real model. Performance claims: none.
