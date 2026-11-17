# 2026-11-17_055719Z_tandemforge_3f41b98 — Bandit on TandemForge C3 routing

- **Date (UTC) / duration:** 2026-11-17T05:57:19Z / 0.7 s
- **Requested by / task or thread:** client-discovery-C3
- **Commit / branch / PR:** 3f41b98 / TandemForge:claude/project-thread-c44h2m
- **Area / components under test:** tandemforge (scan test)
- **Machine:** cloud container

## What was tested and why

Bandit medium and up on the nine changed Python files.

## How it was run

bandit -ll on the changed files.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 1; duration 0.7 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 1.

## How to reproduce

Check out commit `3f41b98` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_055719Z_tandemforge_3f41b98`
