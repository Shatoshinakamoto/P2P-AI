# 2026-11-17_210510Z_release_fa61298 — release.py tests after merging main into PR 594

- **Date (UTC) / duration:** 2026-11-17T21:05:10Z / 1.4 s
- **Requested by / task or thread:** Claude (housekeeping thread)
- **Commit / branch / PR:** fa612981f05b007c12bad5e59fe49ec0ee6705cc / PR #594 merged with main
- **Area / components under test:** release (unit test)
- **Machine:** cloud container

## What was tested and why

scripts/test_release.py on the PR 594 branch merged with main (verify --images, SETUP_ONLY_SANDBOXES, rotated key)

## How it was run

python3 -m pytest -q scripts/test_release.py

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 1.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

python3 -m pytest -q scripts/test_release.py

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_210510Z_release_fa61298`
