# 2026-12-07_090852Z_gateway_9fc70df — NR-7 gateway: full Go gateway suite with per-engine slot caps and demand shares

- **Date (UTC) / duration:** 2026-12-07T09:08:52Z / 152.9 s
- **Requested by / task or thread:** W1 NEXUS runtime thread (NR-7)
- **Commit / branch / PR:** 9fc70df3428c0f12b3bcc2ad844d077cfa5e0699 / claude/project-thread-hkmdqq
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

Full Go gateway suite after NR-7: per-engine in-flight caps from a dual-engine node's lane slots (Acquire/Release/excludeReason/Saturated), decayed engine demand shares, engine_demand in the heartbeat answer only to native-lane nodes, admin engine_ledger status; plus every existing test.

## How it was run

cd P2P-AI-Gateways/Go && go test ./... -count=1 (cloud container).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 8, failed 0, skipped 3 (packages); exit code 0; duration 152.9 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `9fc70df3428c` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_090852Z_gateway_9fc70df`
