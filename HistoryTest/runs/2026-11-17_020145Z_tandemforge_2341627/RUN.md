# 2026-11-17_020145Z_tandemforge_2341627 — TandemForge full Python suite after the private /dev/shm fix

- **Date (UTC) / duration:** 2026-11-17T02:01:45Z / 68.3 s
- **Requested by / task or thread:** claude
- **Commit / branch / PR:** 2341627 / tandemforge:claude/project-thread-c44h2m
- **Area / components under test:** tandemforge (unit test)
- **Machine:** cloud container

## What was tested and why

Whole TandemForge backend suite (root), after making /dev/shm private per host-runner job

## How it was run

pytest in packages/python

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 68.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `2341627` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_020145Z_tandemforge_2341627`
