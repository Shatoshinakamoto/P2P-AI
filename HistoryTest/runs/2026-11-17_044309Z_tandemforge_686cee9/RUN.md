# 2026-11-17_044309Z_tandemforge_686cee9 — Semgrep on the phase 5b TandemForge files

- **Date (UTC) / duration:** 2026-11-17T04:43:09Z / 3.6 s
- **Requested by / task or thread:** TandemForge-interop-phase-5b
- **Commit / branch / PR:** 686cee9984602ed3077f4133e83a78c15f12e26b / claude/project-thread-c44h2m (test harness at d16876d246e560841d121762bc7196bdbed6797b)
- **Area / components under test:** tandemforge (scan test)
- **Machine:** cloud container

## What was tested and why

SAST on the changed host runner and node files.

## How it was run

semgrep scan --config p/python --error --metrics=off on the six files.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 1; duration 3.6 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 1.

## How to reproduce

Check out commit `686cee998460` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_044309Z_tandemforge_686cee9`
