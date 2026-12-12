# Partial-row closure and residual tracker, part H (2026-12-12)

Third closure pass over the rows still `[~]` (EMBODIED-NETWORK-PLAN excluded), after the day's builds: the skip gate
`scripts/check_required_tests.py`, the status schema test, JSON job logs in the Go and Python nodes, C++ caller cancel,
token streaming and stage-open version negotiation (PRC-F-09 to PRC-F-11), job failover (PRC-E-26), the tier prompt
check (PRC-G-08), node limits and caps, and the IDE I6/I7/X audit. A row is marked done only when the work the row
itself describes is built and evidenced; every missing piece is an unchecked item here or on pages A to G (reused ids).
Kinds: **PC** = owner's Windows PC or a real live run; **BUILD** = code not written; **HW** = hardware the project
lacks; **OWNER** = owner decision. No code was written in this pass; evidence is the files and tests cited on pages E, F and G.

## New items

- [ ] PRC-H-01 (BUILD) Call `scripts/check_required_tests.py` from the maintainer's local CI (`docker-p2p` / `p2p.py` test runs) so an unexpected skip fails the local run today; GitHub gating stays PRC-A-25.
- [ ] PRC-H-02 (BUILD) Full JSON job-log fields (`event_id`, `peer_id`, `job_id`, `stage_id`, `model_digest`, timings) in the Rust, TypeScript and C++ nodes; today they carry the request-id job lines and opt-in JSON only (Go and Python have all fields).
- [ ] PRC-H-03 (PC) C++ stage head caller cancel, token streaming and version negotiation across two real hosts with real GPU stages (loopback tests only so far); the gateway route is PRC-G-04, ROCm/CUDA builds PRC-D-05.
- [ ] PRC-H-04 (PC) IDE checks of IDE ROADMAP I8g: I6a live Open VSX install, I6b webview, I7 side-by-side TandemForge real-model run, X in a real VSCodium (I6, I7 and X are built, PRC-F-12 to PRC-F-14).
- [ ] PRC-H-05 (BUILD) Tier prompt check: retry the tier once before stopping the climb, and a stronger check than the keyword heuristic (Jidoka "retry or escalate").
- [ ] PRC-H-06 (BUILD) Enrolment: attest a node's hardware claims (today they are self-reported).
- [ ] PRC-H-07 (BUILD) Traceability matrix: add checkable references (file, test or HistoryTest run) to the rows with none (R-004, R-022, R-023, R-035, R-052, R-060, R-062, R-064, R-065, R-067), and extend `scripts/audit_traceability.py` to check that a cited test name sits in the cited file and that the status symbol agrees with a passing run (today it checks existence only).
- [ ] PRC-H-08 (BUILD) Run `scripts/audit_traceability.py --check` from the local CI so a new broken reference fails the run.
- [ ] PRC-H-09 (PC) Live chaos run on the owner's PC: `scripts/load-soak.sh --chaos daemon|disk|memory` with the `--allow-*` flags (dry-run first), archived in HistoryTest; also check `deploy/compose.chaos-disk.yml` with `docker compose config` and that the memory stress really gets node-b OOM-killed (the `head | tr` stress is untested on a real node image).
- [ ] PRC-H-10 (BUILD) G-17: boards on the Develop tab (D25, D26, engine thread); the desktop "My boards" are local only.
- [ ] PRC-H-11 (BUILD) G-08: debug inside the dev stack (IDE or debugger attached to the `p2p.py dev up` containers); `dev up` only starts the stack.

## Rows closed (13): remaining work

(Fourth pass, 2026-12-12: NEXT_TODO 110 and NEXUS-NODES-RESTRUCTURE 13 closed; see the end of this page.)

- NEXT_TODO 95 (project/session APIs ... failover) and 101 (file-to-artifact tests ... cross-node recovery): job failover and the fake-node artifact test are built (PRC-E-26); remaining PRC-E-27 (PC), PRC-A-12 (PC), PRC-B-59 (HW).
- NEXT_TODO 285 (shared result format, skip gate): remaining PRC-A-25 (OWNER), PRC-H-01.
- NEXT_TODO 313 and 410 (structured logs, status schema): `test_status_schema.py` and Go/Python node JSON fields built (PRC-E-10, PRC-E-11); remaining PRC-H-02.
- NEXT_TODO 367 (session cancellation): C++ caller cancel and bounded cleanup tests built (PRC-E-16); remaining PRC-H-03.
- MASTER-TODO 222 (negotiation, streaming, cancel): PRC-F-09 to PRC-F-11 built; remaining PRC-H-03, PRC-G-04, PRC-G-13.
- MASTER-TODO 290 (Agentic IDE): I6, I7, X built in P2P-AI-IDE; remaining PRC-H-04.
- R-012 and brainstorm/01 Jidoka: tier prompt check built (PRC-G-08); remaining PRC-H-05.
- production-readiness Limits (PRC-F-30), Enrolment (PRC-G-13, PRC-H-06), Ops (PRC-F-31, PRC-H-02): closed to done.

## Left partial (19), with the reason

- NEXT_TODO 110 and 137: per-row audit of REQUIREMENTS_TRACEABILITY not written (PRC-E-25).
- NEXT_TODO 388, R-067: ROCm/CUDA/Metal need hardware (PRC-A-10, PRC-D-05, PRC-G-17); native engine option not built (PRC-G-16).
- NEXT_TODO 414: Docker-daemon, disk and memory chaos not built (PRC-E-17).
- MASTER-TODO 86: the row is the two-host TLS run, stages 2 and 3 (PRC-A-12).
- brainstorm/04 nexus-native: parity gate failures open (PRC-G-31, PRC-G-32).
- production-readiness Build (CI off, PRC-A-25), Tests (no 24 h soak or two-machine run, PRC-F-03), AuthN/Z (apps not signing in through the account service), Transport (no WAN run with real certificates, PRC-A-12), Inference (sharded path not routed, PRC-G-04).
- NEXUS-NODES-RESTRUCTURE 13 and G-08: `p2p.py dev up` not built (PRC-G-26, PRC-G-27).
- G-01 (PRC-G-22, PRC-G-23), G-02 (D6 probe PRC-G-24), G-04 (PRC-G-25), G-17 (editable boards PRC-G-28), G-26 (replay harness PRC-G-29): the goal itself is not delivered.

## Fourth pass (2026-12-12): closed 2, left 5

Evidence: [scripts run](../../HistoryTest/runs/2026-12-12_160443Z_scripts_af72936/RUN.md), [sched-replay run](../../HistoryTest/runs/2026-12-12_160444Z_sched-replay_af72936/RUN.md), [desktop run](../../HistoryTest/runs/2026-12-12_160446Z_desktop_af72936/RUN.md).
- Closed: NEXT_TODO 110 (per-row audit built, `scripts/audit_traceability.py`; remaining PRC-H-07, PRC-H-08) and NEXUS-NODES-RESTRUCTURE 13 (`p2p.py dev up` built; remaining PRC-G-27).
- NEXT_TODO 137: matrix still has 10 rows with no checkable reference (PRC-H-07).
- NEXT_TODO 414: chaos modes built but never run live (PRC-H-09).
- G-08: live run PRC-G-27; debug path PRC-H-11. G-17: PC screen check PRC-G-28b; Develop-tab boards PRC-H-10. G-26: EV-1 built; EV-2 to EV-4 PRC-G-29a to PRC-G-29c.
