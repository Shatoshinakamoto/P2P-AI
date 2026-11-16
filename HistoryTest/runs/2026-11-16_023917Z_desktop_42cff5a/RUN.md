# 2026-11-16_023917Z_desktop_42cff5a — Retest after merging main (#499-#503) into PR 497

- **Date (UTC) / duration:** 2026-11-16T02:39:17Z / 49.9 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 42cff5ad600166258a847ce1abf0da6cbb9b5028 / #497
- **Area / components under test:** desktop (unit test)
- **Machine:** cloud container

## What was tested and why

Desktop core tests, the Go node tests and the hardware-profile tests after the merge, plus the view's type check and tests.

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 1, failed 0, skipped 0 (packages); exit code 0; duration 49.9 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `42cff5ad6001` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-16_023917Z_desktop_42cff5a`
