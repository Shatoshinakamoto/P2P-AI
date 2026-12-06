# 2026-12-06_052955Z_gateway_0919e88 — Go gateway tests after ADR-039 M2 upstream load

- **Date (UTC) / duration:** 2026-12-06T05:29:55Z / 138.6 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 0919e88d8cc4a3ce0433e1c54b0a1c0f6d7d9983 (plus uncommitted changes) / M2
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

go vet + go test ./... in P2P-AI-Gateways/Go with upstream_load.go (available_slots/queued/standby)

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 8, failed 0, skipped 2 (packages); exit code 0; duration 138.6 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `0919e88d8cc4` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-06_052955Z_gateway_0919e88`
