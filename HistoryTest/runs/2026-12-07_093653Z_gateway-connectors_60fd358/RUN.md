# 2026-12-07_093653Z_gateway-connectors_60fd358 — CN1 API docs check

- **Date (UTC) / duration:** 2026-12-07T09:36:53Z / 0.4 s
- **Requested by / task or thread:** Claude
- **Commit / branch / PR:** 60fd358d / not recorded
- **Area / components under test:** gateway-connectors (scan test)
- **Machine:** cloud container

## What was tested and why

check_api_docs: the new /v1/connectors routes are documented

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 1; duration 0.4 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 1.

## How to reproduce

Check out commit `60fd358d` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_093653Z_gateway-connectors_60fd358`
