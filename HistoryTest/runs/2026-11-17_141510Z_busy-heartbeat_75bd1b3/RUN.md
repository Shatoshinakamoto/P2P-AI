# 2026-11-17_141510Z_busy-heartbeat_75bd1b3 — AFTER the fix: python nodes, busy-model mock (8 s answers, status reads stall)

- **Date (UTC) / duration:** 2026-11-17T14:15:10Z / 42.7 s
- **Requested by / task or thread:** thread:fix-gateway-heartbeat-timeout
- **Commit / branch / PR:** 75bd1b3fd9c8413feebf7a42e1986231c8ec43b3 / claude/project-thread-s7n6l5
- **Area / components under test:** busy-heartbeat (e2e test)
- **Machine:** cloud container

## What was tested and why

The same reproduction on this branch: busy nodes must stay routed and every request answered.

## How it was run

--mock-busy 8 --requests 12, 4 clients, 2 nodes, gateway defaults.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 42.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `75bd1b3fd9c8` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_141510Z_busy-heartbeat_75bd1b3`
