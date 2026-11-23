# 2026-11-23_075205Z_reach-gateway_d22563d — PC r8d: reach 5b, gateway 9a/9b/9c-limits, desktop connectivity, NAT e2e all scenarios

- **Date (UTC) / duration:** 2026-11-23T07:52:05Z / not recorded
- **Requested by / task or thread:** roadmap rank 4+ thread (r8d)
- **Commit / branch / PR:** d22563db959e46a21f81f0ed6d78f01324e2aa0e / claude/project-thread-2jylpu
- **Area / components under test:** reach-gateway (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

Windows PC check of the local commits up to d22563db: reach phase 5b per-link stats (Go reach and p2preach tests, desktop connectivity tests), gateway reputation (9a), output checks (9b) and enrollment limits (9c part 1) via the whole Go gateway package, and the Docker NAT punch end-to-end suite with every scenario including IPv6 and the 5b log check.

## How it was run

Bundle of the branch at d22563db copied to the PC (SHA-256 55dcd331... matched on both sides), cloned to D:\p2p-ai-ci\r8d, run hidden by run-r8d.cmd: go vet + go test ./internal/reach/ ./cmd/p2preach/; go test ./internal/gateway/; go test -run Reputation -v; cargo test --lib connectivity in P2P-AI-Desktop/core; python3 scripts/punch_nat_e2e.py --scenario all on Docker Desktop 29.9.2.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Go reach: 64 passed, 1 failed, 2 skipped (Python interop needs P2P_PY_DIALER; root check). p2preach ok. Gateway package ok (185 s). Reputation tests 7/7. Desktop connectivity 9/9. NAT e2e 131 passed, 0 failed across cone, symmetric, rendezvous, rendezvous-dir, portmap, portmap-tcp, ipv6, python-cone, python-symmetric.

passed 212, failed 1, skipped 2.

## Failures and analysis

TestPunchTCPPathWhenUDPBlocked: 'the TCP path reports no round trip'. On Windows the clock is coarse, so a loopback TCP connect measures 0 and RTT() returned 0 (read as no sample). Fixed after this run: dialTCPPath floors the measured connect at 1 microsecond (P2P-AI-Nodes/Go/internal/reach/punch.go). Needs a PC re-run (r8e) to confirm.

## Verdict: partial

No reason recorded.

## How to reproduce

Copy a git bundle of the branch to the PC and run D:\p2p-ai-ci\run-r8d.cmd (artifact here).

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/run-r8d.cmd`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/r8d-desktop.log`: log of the run
- `logs/r8d-gateway.log`: log of the run
- `logs/r8d-go.log`: log of the run
- `logs/r8d-punch.log`: log of the run
- `logs/r8d-reputation.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/r8d-bundle-sha.txt`: result file
- `results/r8d-docker.txt`: result file
- `results/r8d-done.txt`: result file
- `results/r8d-sha.txt`: result file
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_075205Z_reach-gateway_d22563d`
