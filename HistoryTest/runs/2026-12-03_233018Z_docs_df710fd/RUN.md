# 2026-12-03_233018Z_docs_df710fd — capacity_model section 17 (ladder Markov chains) unit tests

- **Date (UTC) / duration:** 2026-12-03T23:30:18Z / 5.5 s
- **Requested by / task or thread:** brainstorm Pass 7
- **Commit / branch / PR:** df710fde2c6b5aae348304e8ed201fa612380ca4 / 658
- **Area / components under test:** docs (unit test)
- **Machine:** cloud container

## What was tested and why

scripts/test_capacity_model.py incl. Pass7Tests and calculations.md freshness

## How it was run

python3 -I -m unittest discover -s scripts -p test_capacity_model.py

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 40, failed 0, skipped 0 (tests); exit code 0; duration 5.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `df710fde2c6b` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-03_233018Z_docs_df710fd`
