# 2026-12-08_030207Z_scripts_8fcbc6c — toolcall_scorecard.py --save-score (tool-capability item 12)

- **Date (UTC) / duration:** 2026-12-08T03:02:07Z / 1.0 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 8fcbc6cc05c16d67c4d6ba7d588565aaf17c4b7a / not recorded
- **Area / components under test:** scripts (unit test)
- **Machine:** cloud container

## What was tested and why

unit tests of scripts/toolcall_scorecard.py incl. the new --save-score writer

## How it was run

python3 scripts/test_toolcall_scorecard.py -v

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 12, failed 0, skipped 0 (tests); exit code 0; duration 1.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `8fcbc6cc05c1` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-08_030207Z_scripts_8fcbc6c`
