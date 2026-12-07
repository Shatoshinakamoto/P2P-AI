# 2026-12-07_071408Z_gateway_ec1c740 — Phase routing P11-5/P11-7 on main 447cd169: full gateway + Go node packages (cloud)

- **Date (UTC) / duration:** 2026-12-07T07:14:08Z / not recorded
- **Requested by / task or thread:** claude
- **Commit / branch / PR:** ec1c7407e310ef5d5f244d8441b08c6108bdb978 / claude/project-thread-vvj6e2 (phase routing PR)
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

Phase routing rebased on main (with NR-15 fit host budget and M4); full gateway package and all Go node packages

## How it was run

go vet + go test -count=1 ./internal/gateway/ (P2P-AI-Gateways/Go); go vet ./... + go test -count=1 ./... (P2P-AI-Nodes/Go)

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

gateway ok 134.0s; node: all 8 test packages ok

passed 9, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Run the commands above at this commit

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/ph-gw.log`: log of the run
- `logs/ph-node.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_071408Z_gateway_ec1c740`
