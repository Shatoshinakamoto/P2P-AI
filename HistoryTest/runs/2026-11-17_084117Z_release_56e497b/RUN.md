# 2026-11-17_084117Z_release_56e497b — Baseline: peer-node sandbox-image test on main

- **Date (UTC) / duration:** 2026-11-17T08:41:17Z / 0.3 s
- **Requested by / task or thread:** Finish housekeeping and leftover work
- **Commit / branch / PR:** 56e497b / not recorded
- **Area / components under test:** release (unit test)
- **Machine:** cloud container

## What was tested and why

Shows the desktop-commander-debian12 failure exists on main before this branch

## How it was run

pytest 8.4.2 in a worktree of origin/main

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 1; duration 0.3 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 1.

## How to reproduce

Check out commit `56e497b` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_084117Z_release_56e497b`
