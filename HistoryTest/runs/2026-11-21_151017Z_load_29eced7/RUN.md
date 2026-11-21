# 2026-11-21_151017Z_load_29eced7 — PC real-model load, Go nodes, main 29eced7: 0 answered (status-read bound)

- **Date (UTC) / duration:** 2026-11-21T15:10:17Z / not recorded
- **Requested by / task or thread:** thread:fix-gateway-heartbeat-timeout
- **Commit / branch / PR:** 29eced74 / main
- **Area / components under test:** load (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

Same as the Python run, with Go nodes.

## How it was run

As the Python run, --lang go.

Only a written report of this run is available here: the raw logs are not in this folder.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

2968 requests, 0 ok, 2968 refused with 503, 0 errors; VERDICT pass printed, recorded as fail. 869 guard 429 refusals.

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

Same cause as the Python run (2 s bound against a 2.3 s /api/tags).

## Verdict: fail

No reason recorded.

## How to reproduce

Check out commit `29eced74` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_151017Z_load_29eced7`
