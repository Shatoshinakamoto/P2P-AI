# 2026-11-15_212741Z_gateway_ab99d2e — Mutation check: the new tests with the old hasModel rule restored (expected to fail)

- **Date (UTC) / duration:** 2026-11-15T21:27:41Z / 5.9 s
- **Requested by / task or thread:** Attached nodes with nothing loaded (enterprise-release thread)
- **Commit / branch / PR:** ab99d2e52ec754aaba8a547d1be0693a79499230 (plus uncommitted changes) / local/attached-empty-models
- **Area / components under test:** gateway (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

Shows the two new tests catch the bug: scheduler.go's hasModel temporarily back to 'empty list means any model' for every node (uncommitted change, reverted right after). Expected verdict: fail.

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 0, failed 2, skipped 0 (tests); exit code 1; duration 5.9 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 1.

## How to reproduce

Check out commit `ab99d2e52ec7` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_212741Z_gateway_ab99d2e`
