# 2026-11-21_180149Z_tandemforge-a11y_d75d0df — TandemForge accessibility audit after fixes (R5)

- **Date (UTC) / duration:** 2026-11-21T18:01:49Z / 79.9 s
- **Requested by / task or thread:** Finish the TandemForge and IDE roadmaps
- **Commit / branch / PR:** d75d0df / TandemForge claude/project-thread-8u4b8a
- **Area / components under test:** tandemforge-a11y (scan test)
- **Machine:** cloud container

## What was tested and why

axe-core 4.14.0 WCAG 2.0/2.1/2.2 A and AA rules plus best practices on all 17 pages in dark and light themes, skip-link and focus-ring checks, after the R5 fixes. Baseline: run 2026-11-21_173859Z_tandemforge-a11y_381bdc5.

## How it was run

Backend on 127.0.0.1:8799 (in-memory DB, built UI), node scripts/a11y.mjs --json

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 34, failed 0, skipped 0 (packages); exit code 0; duration 79.9 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `d75d0df` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/r5-final.json`: result file
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_180149Z_tandemforge-a11y_d75d0df`
