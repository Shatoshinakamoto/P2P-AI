# 2026-11-17_050641Z_desktop_d84ca87 — Post-merge check before merging PR #512, without the Python step

- **Date (UTC) / duration:** 2026-11-17T05:06:41Z / 107.4 s
- **Requested by / task or thread:** Claude
- **Commit / branch / PR:** d84ca878fce3f4b8784e69a738ebc420b8f4b655 / PR #512
- **Area / components under test:** desktop (unit test)
- **Machine:** cloud container

## What was tested and why

Main brought only Python node changes, which PR #512 does not touch. Desktop core tests, desktop app view tests and UI smoke, Go gateway build, vet and the gateway test package on the merged tree.

## How it was run

One set -e chain from the repository root.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 3, failed 0, skipped 1 (packages); exit code 0; duration 107.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Run command.txt from the repository root.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_050641Z_desktop_d84ca87`
