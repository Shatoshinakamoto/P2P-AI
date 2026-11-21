# 2026-11-21_203627Z_tandemforge-a11y_94f7574 — TandemForge accessibility scan after R1c

- **Date (UTC) / duration:** 2026-11-21T20:36:27Z / 79.1 s
- **Requested by / task or thread:** Finish the TandemForge and IDE roadmaps
- **Commit / branch / PR:** 94f7574 / TandemForge claude/project-thread-8u4b8a
- **Area / components under test:** tandemforge-a11y (e2e test)
- **Machine:** cloud container

## What was tested and why

WCAG A/AA, best practice, keyboard and focus ring checks on all pages in both themes.

## How it was run

node scripts/a11y.mjs against the same backend.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 34, failed 0, skipped 0 (packages); exit code 0; duration 79.1 s.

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

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_203627Z_tandemforge-a11y_94f7574`
