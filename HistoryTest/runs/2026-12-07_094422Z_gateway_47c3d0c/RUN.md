# 2026-12-07_094422Z_gateway_47c3d0c — E9a gateway tests after merging main (688-692)

- **Date (UTC) / duration:** 2026-12-07T09:44:22Z / 137.8 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 47c3d0c88770aa7fb902b989e248be4190c3aad4 (plus uncommitted changes) / PR 693
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

Go gateway package tests on PR 693 merged with main af5555f3

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 1, failed 0, skipped 0 (packages); exit code 0; duration 137.8 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `47c3d0c88770` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_094422Z_gateway_47c3d0c`
