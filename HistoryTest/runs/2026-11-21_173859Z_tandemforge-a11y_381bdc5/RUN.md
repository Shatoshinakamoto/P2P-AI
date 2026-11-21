# 2026-11-21_173859Z_tandemforge-a11y_381bdc5 — TandemForge accessibility audit, baseline before fixes (R5)

- **Date (UTC) / duration:** 2026-11-21T17:38:59Z / 79.7 s
- **Requested by / task or thread:** Finish the TandemForge and IDE roadmaps
- **Commit / branch / PR:** 381bdc5 / TandemForge claude/project-thread-8u4b8a
- **Area / components under test:** tandemforge-a11y (scan test)
- **Machine:** cloud container

## What was tested and why

First accessibility audit of TandemForge (roadmap R5): axe-core 4.14.0 WCAG 2.0/2.1/2.2 A and AA rules on all 17 pages in the dark and light themes, plus skip-link and visible-focus checks. Baseline before any fix, kept as evidence.

## How it was run

Backend from packages/python on 127.0.0.1:8799 with demo data and the built frontend; node scripts/a11y.mjs --json results/a11y.json (TandemForge working tree on top of 381bdc5, script not yet committed)

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 0, failed 34, skipped 0 (packages); exit code 1; duration 79.7 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 1.

## How to reproduce

Check out commit `381bdc5` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/r5-a11y.json`: result file
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_173859Z_tandemforge-a11y_381bdc5`
