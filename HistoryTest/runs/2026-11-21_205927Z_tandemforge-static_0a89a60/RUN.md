# 2026-11-21_205927Z_tandemforge-static_0a89a60 — TandemForge I7 static checks: ruff, tsc, eslint, i18n, npm audit

- **Date (UTC) / duration:** 2026-11-21T20:59:27Z / 11.5 s
- **Requested by / task or thread:** Finish the TandemForge and IDE roadmaps
- **Commit / branch / PR:** 0a89a60 / TandemForge claude/project-thread-8u4b8a
- **Area / components under test:** tandemforge-static (scan test)
- **Machine:** cloud container

## What was tested and why

Lint, format, type and translation checks after Connected apps and the engine API.

## How it was run

ruff check + format --check on the backend; tsc --noEmit, eslint --max-warnings 0 on the new panel and locale, check-i18n, npm audit in apps/desktop.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 1; duration 11.5 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 1.

## How to reproduce

Check out commit `0a89a60` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_205927Z_tandemforge-static_0a89a60`
