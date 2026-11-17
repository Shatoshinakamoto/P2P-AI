# 2026-11-17_183654Z_busy-heartbeat_f036dc6 — Busy-model mock e2e, Go nodes, after merging main

- **Date (UTC) / duration:** 2026-11-17T18:36:54Z / 57.9 s
- **Requested by / task or thread:** Claude (housekeeping thread)
- **Commit / branch / PR:** f036dc68055bd4318cd200ac529761e6357524ad / PR #592 merged with main
- **Area / components under test:** busy-heartbeat (e2e test)
- **Machine:** cloud container

## What was tested and why

Real gateway plus two Go nodes on the busy-model mock after the merge with main

## How it was run

busy_heartbeat_e2e.py --mock-busy 8 --requests 12 --node go

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 57.9 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

python3 scripts/busy_heartbeat_e2e.py --mock-busy 8 --requests 12 --node go

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_183654Z_busy-heartbeat_f036dc6`
