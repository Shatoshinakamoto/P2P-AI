# 2026-11-17_044313Z_tandemforge_686cee9 — Desktop type check after the copies setting

- **Date (UTC) / duration:** 2026-11-17T04:43:13Z / 8.9 s
- **Requested by / task or thread:** TandemForge-interop-phase-5b
- **Commit / branch / PR:** 686cee9984602ed3077f4133e83a78c15f12e26b / claude/project-thread-c44h2m (test harness at d16876d246e560841d121762bc7196bdbed6797b)
- **Area / components under test:** tandemforge (build test)
- **Machine:** cloud container

## What was tested and why

TypeScript type check of the desktop app after adding the project-copies setting to the node page.

## How it was run

tsc --noEmit -p . in apps/desktop.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 8.9 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `686cee998460` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_044313Z_tandemforge_686cee9`
