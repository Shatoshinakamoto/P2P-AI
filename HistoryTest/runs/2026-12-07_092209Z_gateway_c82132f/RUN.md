# 2026-12-07_092209Z_gateway_c82132f — NR-7 gateway tests after merging main (685, 686)

- **Date (UTC) / duration:** 2026-12-07T09:22:09Z / 133.9 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** c82132fc5f0319f5e622ad8998cbcff963e4e2da / PR 687
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

Go gateway package tests on PR 687 merged with main 7cc91d4d

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 1, failed 0, skipped 0 (packages); exit code 0; duration 133.9 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `c82132fc5f03` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_092209Z_gateway_c82132f`
