# 2026-11-21_152521Z_busy-heartbeat_9a1fd95 — Busy-model mock after the cold-read bound: python nodes

- **Date (UTC) / duration:** 2026-11-21T15:25:21Z / 57.3 s
- **Requested by / task or thread:** thread:fix-gateway-heartbeat-timeout
- **Commit / branch / PR:** 9a1fd955dcfa51d395fbc7deb9c657984941a445 / claude/project-thread-s7n6l5
- **Area / components under test:** busy-heartbeat (e2e test)
- **Machine:** cloud container

## What was tested and why

Busy keep-alive still holds with the 30 s first-read bound

## How it was run

busy_heartbeat_e2e.py --mock-busy 8 --requests 12

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 57.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `9a1fd955dcfa` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_152521Z_busy-heartbeat_9a1fd95`
