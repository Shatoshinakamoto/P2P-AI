# Notes for 2026-11-21_153224Z_master-local_eb8fab4

## 2026-11-21 15:33 UTC

Counts: npm audit 0 vulnerabilities; registry tests 20 passed (7 new for the master); local run 18 passed, 0 failed (38 in all). The code under test is the uncommitted working tree on top of eb8fab4; the commit after this run holds exactly that tree. P2P-AI side: branch claude/project-thread-o1gemy at 8d2e342 (ADR-032 phase 2). Earlier unarchived tries of master_local.py in the same session (not results of the product): 11/17 then 16/17, both test-script mistakes now fixed: p2preach refuses root without its test-only override; the gateway names nodes <name>-<peer id prefix>; the owner's own key needs trusted nodes (default min trust); the hub answers 503 no_capacity until the member's next capacity report carries the new node, so the script now waits for the first answer.
