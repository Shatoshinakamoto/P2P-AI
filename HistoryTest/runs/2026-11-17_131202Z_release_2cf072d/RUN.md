# 2026-11-17_131202Z_release_2cf072d — release tests with SETUP_ONLY_SANDBOXES

- **Date (UTC) / duration:** 2026-11-17T13:12:02Z / 0.6 s
- **Requested by / task or thread:** Finish housekeeping and leftover work
- **Commit / branch / PR:** 2cf072d066c73987b2104f5eea3947139d18b9cc / not recorded
- **Area / components under test:** release (unit test)
- **Machine:** cloud container

## What was tested and why

scripts/test_release.py after naming the Desktop Commander runner setup-only

## How it was run

pytest in a scratch venv

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 0.6 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `2cf072d066c7` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_131202Z_release_2cf072d`
