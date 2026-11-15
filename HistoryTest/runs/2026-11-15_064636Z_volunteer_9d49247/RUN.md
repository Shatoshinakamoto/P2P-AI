# 2026-11-15_064636Z_volunteer_9d49247 — Volunteer options list: checker tests, check, render --check

- **Date (UTC) / duration:** 2026-11-15T06:46:36Z / 0.2 s
- **Requested by / task or thread:** Restructure around one volunteer Docker setup and desktop app
- **Commit / branch / PR:** 9d492477f7908ff9b948c73c5463f9caf57bccb8 / claude/project-thread-ewve7w
- **Area / components under test:** volunteer (unit test)
- **Machine:** cloud container

## What was tested and why

deploy/volunteer/options.json (25 entries) must match setup.sh's flags, choices, ranges and patterns and the Compose profiles; the checker must catch drift and markup in hints; the generated reference page must be current.

## How it was run

python3 -I scripts/test_volunteer_options.py (13 tests: real file passes; unknown flag, forgotten flag, new setup flag, choice drift, range drift, pattern drift, markup in a hint, unknown profile, secret default, bad default, stale page, render markers), then volunteer_options.py check and render --check.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 13, failed 0, skipped 0; exit code 0; duration 0.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

python3 -I scripts/test_volunteer_options.py && python3 -I scripts/volunteer_options.py check && python3 -I scripts/volunteer_options.py render --check

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_064636Z_volunteer_9d49247`
