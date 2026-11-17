# 2026-11-17_090923Z_test-matrix_cc11aa0 — test_matrix real stack on the three dev-core images

- **Date (UTC) / duration:** 2026-11-17T09:09:23Z / 0.2 s
- **Requested by / task or thread:** Finish housekeeping and leftover work
- **Commit / branch / PR:** cc11aa061e9dc99aa299a532f931d72f4498127e / not recorded
- **Area / components under test:** test-matrix (e2e test)
- **Machine:** cloud container

## What was tested and why

scripts/test_matrix_stack_e2e.py on real dev-core-debian12, -ubi9 and -ubuntu2604 images (first run on real images)

## How it was run

default images, --fail-on ubuntu

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 2; duration 0.2 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 2.

## How to reproduce

Check out commit `cc11aa061e9d` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_090923Z_test-matrix_cc11aa0`
