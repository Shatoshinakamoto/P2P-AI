# 2026-11-21_203445Z_tandemforge-static_94f7574 — TandemForge R1c static checks: ruff, tsc, eslint, i18n, npm audit

- **Date (UTC) / duration:** 2026-11-21T20:34:45Z / 11.6 s
- **Requested by / task or thread:** Finish the TandemForge and IDE roadmaps
- **Commit / branch / PR:** 94f7574 / TandemForge claude/project-thread-8u4b8a
- **Area / components under test:** tandemforge-static (scan test)
- **Machine:** cloud container

## What was tested and why

Lint, format, type and translation checks after cluster design templates and versions.

## How it was run

ruff check + format --check on the backend; tsc --noEmit, eslint --max-warnings 0 on the cluster designer folder, check-i18n, npm audit in apps/desktop.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 11.6 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `94f7574` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_203445Z_tandemforge-static_94f7574`
