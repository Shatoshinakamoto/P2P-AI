# 2026-12-07_100029Z_gateway-connectors_7e7595e — check_api_docs after CN2 routes

- **Date (UTC) / duration:** 2026-12-07T10:00:29Z / 0.3 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 7e7595e09a0a02fbaa6f22f90d0623ec5b89ec1d (plus uncommitted changes) / not recorded
- **Area / components under test:** gateway-connectors (scan test)
- **Machine:** cloud container

## What was tested and why

Every gateway route is documented in docs/api

## How it was run

python3 scripts/check_api_docs.py

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 0.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `7e7595e09a0a` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_100029Z_gateway-connectors_7e7595e`
