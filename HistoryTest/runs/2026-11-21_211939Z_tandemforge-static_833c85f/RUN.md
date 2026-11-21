# 2026-11-21_211939Z_tandemforge-static_833c85f — TandemForge R1 policies static checks: ruff, tsc, eslint, i18n, npm audit

- **Date (UTC) / duration:** 2026-11-21T21:19:39Z / 18.0 s
- **Requested by / task or thread:** Finish the TandemForge and IDE roadmaps
- **Commit / branch / PR:** 833c85f / TandemForge claude/project-thread-8u4b8a
- **Area / components under test:** tandemforge-static (scan test)
- **Machine:** cloud container

## What was tested and why

Lint, format, type and translation checks after owner-written policies; the repository's npm run lint (errors fail).

## How it was run

ruff check + format --check on the backend; tsc --noEmit, eslint --max-warnings 0 on the new files, npm run lint, check-i18n, npm audit in apps/desktop.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 18.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `833c85f` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_211939Z_tandemforge-static_833c85f`
