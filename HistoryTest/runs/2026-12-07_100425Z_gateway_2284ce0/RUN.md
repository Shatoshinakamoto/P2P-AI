# 2026-12-07_100425Z_gateway_2284ce0 — E9b+E9c gateway tests after merging main (694, 695)

- **Date (UTC) / duration:** 2026-12-07T10:04:25Z / 151.4 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 2284ce0d6baed947049f9092a1fa868179309d7f / claude/project-thread-hkmdqq (E9b+E9c)
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

Go gateway package tests on the E9b+E9c branch merged with main 8a240b1f

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 1, failed 0, skipped 0 (packages); exit code 0; duration 151.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `2284ce0d6bae` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_100425Z_gateway_2284ce0`
