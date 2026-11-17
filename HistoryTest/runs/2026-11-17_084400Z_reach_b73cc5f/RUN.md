# 2026-11-17_084400Z_reach_b73cc5f — Phase 4 router mapping: all five two-NAT scenarios on the PC, 66 of 66

- **Date (UTC) / duration:** 2026-11-17T08:44:00Z / not recorded
- **Requested by / task or thread:** Claude
- **Commit / branch / PR:** b73cc5f / claude/project-thread-vldxj2
- **Area / components under test:** reach (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

scripts/punch_nat_e2e.py --scenario all with the new portmap scenario: miniupnpd (PCP/NAT-PMP) on router A, NAT B symmetric, gateway agent with --portmap auto. Also re-runs cone, symmetric, rendezvous and rendezvous-dir because the base Compose file's wan network changed (no host masquerade).

## How it was run

Windows PC, Docker Desktop, images built from commit b73cc5f; python scripts/punch_nat_e2e.py --scenario all --out <out>.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

66 passed, 0 failed. portmap: the agent mapped its punch port with PCP (lifetime 600 s); router A held exactly one UDP mapping to the agent; the punch succeeded although NAT B is symmetric (before phase 4 that pair always fell back to the relay, as the symmetric scenario still shows); the second download went over QUIC; after docker compose stop the agent logged the delete and router A held no mapping; no address in the agents' or relay's logs. The other four scenarios passed unchanged.

passed 66, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

git checkout b73cc5f && python scripts/punch_nat_e2e.py --scenario all --out ./punch-out

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/cone-agent-a.log`: log of the run
- `logs/cone-agent-b.log`: log of the run
- `logs/portmap-agent-a.log`: log of the run
- `logs/portmap-agent-b.log`: log of the run
- `logs/portmap-relay.log`: log of the run
- `logs/portmap-router-a-nat.txt`: log of the run
- `logs/portmap-router-a.log`: log of the run
- `logs/rendezvous-agent-a.log`: log of the run
- `logs/rendezvous-agent-b.log`: log of the run
- `logs/rendezvous-dir-agent-a.log`: log of the run
- `logs/rendezvous-dir-agent-b.log`: log of the run
- `logs/runner-output.txt`: log of the run
- `logs/symmetric-agent-a.log`: log of the run
- `logs/symmetric-agent-b.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.json`: result file
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 2 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_084400Z_reach_b73cc5f`
