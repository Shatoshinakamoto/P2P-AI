# 2026-11-17_043345Z_node-python_9465a2d — Semgrep on the Python node's changed files

- **Date (UTC) / duration:** 2026-11-17T04:33:45Z / 3.9 s
- **Requested by / task or thread:** TandemForge interop phase 5b
- **Commit / branch / PR:** 9465a2dbbc7638b3ceeeeec963acae37c842fbdc (plus uncommitted changes) / claude/project-thread-c44h2m
- **Area / components under test:** node-python (scan test)
- **Machine:** cloud container

## What was tested and why

SAST on the files changed for project copies.

## How it was run

semgrep scan --config p/python --error --metrics=off on the four files.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 3.9 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `9465a2dbbc76` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_043345Z_node-python_9465a2d`
