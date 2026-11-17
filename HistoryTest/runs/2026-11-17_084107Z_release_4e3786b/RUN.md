# 2026-11-17_084107Z_release_4e3786b — release.py and setup image tests after the deprecation lines

- **Date (UTC) / duration:** 2026-11-17T08:41:07Z / 2.4 s
- **Requested by / task or thread:** Finish housekeeping and leftover work
- **Commit / branch / PR:** 4e3786ba0f926b6863db7b9dcc2614630121bc24 / not recorded
- **Area / components under test:** release (unit test)
- **Machine:** cloud container

## What was tested and why

scripts/test_release.py and scripts/test_setup_images.py after adding the deprecation lines to README-RELEASE.txt and the old setup scripts

## How it was run

pytest 8.4.2

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 1; duration 2.4 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: partial

The command ended with exit code 1.

## How to reproduce

Check out commit `4e3786ba0f92` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_084107Z_release_4e3786b`
