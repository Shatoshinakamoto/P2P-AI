# 2026-11-17_082521Z_tandemforge_2a94c32 — TandemForge full Python suite with the gateway-mission Stop

- **Date (UTC) / duration:** 2026-11-17T08:25:21Z / 124.3 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 2a94c32 / claude/project-thread-c44h2m
- **Area / components under test:** tandemforge (unit test)
- **Machine:** cloud container

## What was tested and why

All TandemForge Python tests, including the new Stop tests (task cancel, before the run, start in flight, dead gateway, route).

## How it was run

pytest -q in packages/python

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 124.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `2a94c32` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_082521Z_tandemforge_2a94c32`
