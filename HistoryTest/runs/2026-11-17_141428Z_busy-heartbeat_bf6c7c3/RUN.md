# 2026-11-17_141428Z_busy-heartbeat_bf6c7c3 — BEFORE the fix: python nodes, busy-model mock (8 s answers, status reads stall)

- **Date (UTC) / duration:** 2026-11-17T14:14:28Z / 42.0 s
- **Requested by / task or thread:** thread:fix-gateway-heartbeat-timeout
- **Commit / branch / PR:** bf6c7c31 / claude/project-thread-s7n6l5 (test harness at 75bd1b3f)
- **Area / components under test:** busy-heartbeat (e2e test)
- **Machine:** cloud container

## What was tested and why

Reproduction of the PC real-model failure on main bf6c7c31 (gateway and nodes without the fix), with this branch's e2e script and mock copied in. Expected to fail like the PC runs.

## How it was run

Worktree of origin/main plus scripts/busy_heartbeat_e2e.py and deploy/mock_ollama.py from 75bd1b3f; --mock-busy 8 --requests 12, 4 clients, 2 nodes, gateway defaults.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 1; duration 42.0 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 1.

## How to reproduce

Check out commit `bf6c7c31` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_141428Z_busy-heartbeat_bf6c7c3`
