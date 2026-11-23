# 2026-11-22_200619Z_busy-heartbeat_e986e7a — Busy-model mock (stalling status reads): go nodes

- **Date (UTC) / duration:** 2026-11-22T20:06:19Z / 28.1 s
- **Requested by / task or thread:** thread:fix-gateway-heartbeat-timeout
- **Commit / branch / PR:** e986e7a03dff38d6fdfa7c64c731a49928dfe4d1 / claude/project-thread-s7n6l5
- **Area / components under test:** busy-heartbeat (e2e test)
- **Machine:** cloud container

## What was tested and why

Original busy keep-alive repro still passes with the new status reads

## How it was run

busy_heartbeat_e2e.py --node go --mock-busy 8 --requests 12

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 28.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `e986e7a03dff` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-22_200619Z_busy-heartbeat_e986e7a`
