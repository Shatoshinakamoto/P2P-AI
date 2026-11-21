# 2026-11-21_155825Z_busy-heartbeat_e2a46c4 — PC-like mock through ollama-guard: python nodes

- **Date (UTC) / duration:** 2026-11-21T15:58:25Z / 109.5 s
- **Requested by / task or thread:** thread:fix-gateway-heartbeat-timeout
- **Commit / branch / PR:** e2a46c404c9a3c4d587aa759e6ba01362b9ef670 / claude/project-thread-s7n6l5
- **Area / components under test:** busy-heartbeat (e2e test)
- **Machine:** cloud container

## What was tested and why

Busy nodes behind the real guard with a 2.3 s /api/tags and non-stalling status reads; the guard must refuse nothing

## How it was run

busy_heartbeat_e2e.py --mock-busy 3 --mock-tags-ms 2300 --mock-no-stall --guard --clients 8 --requests 80

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 109.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `e2a46c404c9a` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_155825Z_busy-heartbeat_e2a46c4`
