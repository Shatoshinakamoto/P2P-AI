# 2026-11-17_131711Z_licences_1194595 — Licence review with the node-punch lockfile

- **Date (UTC) / duration:** 2026-11-17T13:17:11Z / 3.5 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 1194595fc54d71cfe21bbb38c6d76099f5c1a9ff / not recorded
- **Area / components under test:** licences (scan test)
- **Machine:** cloud container

## What was tested and why

Licence review over all lockfiles after adding deploy/requirements/node-punch.txt

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 1; duration 3.5 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 1.

## How to reproduce

Check out commit `1194595fc54d` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_131711Z_licences_1194595`
