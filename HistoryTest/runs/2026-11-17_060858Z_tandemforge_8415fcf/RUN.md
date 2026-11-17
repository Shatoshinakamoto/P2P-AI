# 2026-11-17_060858Z_tandemforge_8415fcf — TandemForge suite with saved gateway usage counters

- **Date (UTC) / duration:** 2026-11-17T06:08:58Z / 82.4 s
- **Requested by / task or thread:** client-discovery-C3-usage
- **Commit / branch / PR:** 8415fcf / TandemForge:claude/project-thread-c44h2m
- **Area / components under test:** tandemforge (unit test)
- **Machine:** cloud container

## What was tested and why

Whole TandemForge Python suite at 8415fcf, including tests/test_p2pai_routing.py (16: counters survive a restart, broken counters file fails closed, saved env caps, reset route).

## How it was run

pytest -q tests/ in packages/python, Python 3.13 scratch venv.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 1; duration 82.4 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 1.

## How to reproduce

Check out commit `8415fcf` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_060858Z_tandemforge_8415fcf`
