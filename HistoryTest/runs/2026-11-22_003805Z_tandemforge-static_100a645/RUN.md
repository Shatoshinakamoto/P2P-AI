# 2026-11-22_003805Z_tandemforge-static_100a645 — TandemForge ruff on the Windows test fix

- **Date (UTC) / duration:** 2026-11-22T00:38:05Z / 1.9 s
- **Requested by / task or thread:** Finish the TandemForge and IDE roadmaps
- **Commit / branch / PR:** 100a645 / TandemForge claude/project-thread-8u4b8a
- **Area / components under test:** tandemforge-static (scan test)
- **Machine:** cloud container

## What was tested and why

ruff check and ruff format --check on the backend.

## How it was run

ruff from the test venv.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 1; duration 1.9 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 1.

## How to reproduce

Check out commit `100a645` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-22_003805Z_tandemforge-static_100a645`
