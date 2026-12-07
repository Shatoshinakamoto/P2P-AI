# 2026-12-07_111458Z_scripts-py_04375d3 — main verification: every scripts/test_*.py run as python3 -I <file>

- **Date (UTC) / duration:** 2026-12-07T11:14:58Z / 111.8 s
- **Requested by / task or thread:** main verification 2026-12-07
- **Commit / branch / PR:** 04375d3d65b58eaf7f5bedf0489c553870038bf1 / not recorded
- **Area / components under test:** scripts-py (unit test)
- **Machine:** cloud container

## What was tested and why

Not described.

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 16, failed 2, skipped 0 (tests); exit code 1; duration 111.8 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 1.

## How to reproduce

Check out commit `04375d3d65b5` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_111458Z_scripts-py_04375d3`
