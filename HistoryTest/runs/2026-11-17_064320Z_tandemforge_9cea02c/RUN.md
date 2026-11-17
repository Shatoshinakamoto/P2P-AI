# 2026-11-17_064320Z_tandemforge_9cea02c — TandemForge suite with the gateway mission view (after the settings test fix)

- **Date (UTC) / duration:** 2026-11-17T06:43:20Z / 83.6 s
- **Requested by / task or thread:** client-discovery-C4b
- **Commit / branch / PR:** 9cea02c / TandemForge:claude/project-thread-c44h2m
- **Area / components under test:** tandemforge (unit test)
- **Machine:** cloud container

## What was tested and why

Whole TandemForge Python suite at 9cea02c, re-run after 2026-11-17_064115Z failed in test_project_settings.py.

## How it was run

pytest -q tests/ in packages/python, Python 3.13 scratch venv.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 83.6 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `9cea02c` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_064320Z_tandemforge_9cea02c`
