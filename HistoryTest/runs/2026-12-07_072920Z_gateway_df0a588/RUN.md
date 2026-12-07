# 2026-12-07_072920Z_gateway_df0a588 — Go gateway vet + tests with M9/M10 routing setup and inject relay

- **Date (UTC) / duration:** 2026-12-07T07:29:20Z / 133.5 s
- **Requested by / task or thread:** ADR-039 M9/M10 thread
- **Commit / branch / PR:** df0a5889c7dddbcf852815ed46174949d69ddab8 / claude/project-thread-bfm2wz
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

Whole Go gateway, including the new routing setup, combos, RTK, picker, decision model and NEXUS inject relay tests (routing_combos_test.go, routing_inject_test.go)

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 8, failed 0, skipped 3 (packages); exit code 0; duration 133.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `df0a5889c7dd` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_072920Z_gateway_df0a588`
