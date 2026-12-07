# 2026-12-06_230446Z_local-ci_f2f2917 — PC local-ci re-run on PR 664 (M3b-M3d): test-all pass

- **Date (UTC) / duration:** 2026-12-06T23:04:46Z / 1174.0 s
- **Requested by / task or thread:** Pheonix
- **Commit / branch / PR:** f2f29170c7378d95b59dc3e8e9e72cc0af6e0380 / PR 664
- **Area / components under test:** local-ci (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

manual re-run of test-all for PR 664 after the timing failures of 211704Z

## How it was run

local_ci.py once --force on the PC (Windows), started after the scheduled pass finished

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 1, failed 0, skipped not counted; duration 1174.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Check out commit `f2f29170c737` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/pass-230446Z.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-06_230446Z_local-ci_f2f2917`
