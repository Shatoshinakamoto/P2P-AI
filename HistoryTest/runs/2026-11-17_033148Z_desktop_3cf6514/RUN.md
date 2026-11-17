# 2026-11-17_033148Z_desktop_3cf6514 — Desktop app: Load a model on nodes (admin port step 2), core + app + UI smoke (rerun after fmt)

- **Date (UTC) / duration:** 2026-11-17T03:31:48Z / 15.1 s
- **Requested by / task or thread:** Claude
- **Commit / branch / PR:** 3cf65141176f3721bb4ab729266eeb552962f4f3 / PR #512
- **Area / components under test:** desktop (unit test)
- **Machine:** cloud container

## What was tested and why

Core pull_model input checks, pull answer parsing (200 and 502, bounded, cleaned), fmt/clippy, all core tests, app unit tests, type check, build and the Playwright UI smoke with the new Load a model check. Replaces 2026-11-17_033123Z (invalid: fmt failed and skipped the core part).

## How it was run

set -e chain so a failing step stops the run with a non-zero exit.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 15.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Run command.txt from the repository root.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_033148Z_desktop_3cf6514`
