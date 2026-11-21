# 2026-11-21_163623Z_node-python_bbc3b5c — Python node full suite with /activity

- **Date (UTC) / duration:** 2026-11-21T16:36:23Z / 188.0 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** bbc3b5c44ad4af2ac15db194f4270d65e0efa842 / not recorded
- **Area / components under test:** node-python (unit test)
- **Machine:** cloud container

## What was tested and why

Cross-language activity list (NODE-SPEC 9.1) added to the node; shared vectors in spec/vectors.json activity

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 188.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `bbc3b5c44ad4` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_163623Z_node-python_bbc3b5c`
