# 2026-12-07_111807Z_scripts-py_0d6a9f0 — main verification: every scripts/test_*.py after the fixes

- **Date (UTC) / duration:** 2026-12-07T11:18:07Z / 102.7 s
- **Requested by / task or thread:** main verification 2026-12-07
- **Commit / branch / PR:** 0d6a9f0c43a33676bdcc1f0487e9d40d5b15f801 / not recorded
- **Area / components under test:** scripts-py (unit test)
- **Machine:** cloud container

## What was tested and why

Not described.

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 0, failed 1, skipped 0 (packages); exit code 1; duration 102.7 s.

## Failures and analysis

test_matrix_stack_e2e.py needs the runner image p2p-ai/sandbox:dev-core-debian12, which this cloud container does not have (environment, not a product fault).

## Verdict: fail

The command ended with exit code 1.

## How to reproduce

Check out commit `0d6a9f0c43a3` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_111807Z_scripts-py_0d6a9f0`
