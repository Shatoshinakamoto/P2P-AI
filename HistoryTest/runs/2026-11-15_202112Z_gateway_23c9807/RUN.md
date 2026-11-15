# 2026-11-15_202112Z_gateway_23c9807 — Go gateway suite (go1.27.3) with the 5-50 ms failover re-plan pause

- **Date (UTC) / duration:** 2026-11-15T20:21:12Z / 102.4 s
- **Requested by / task or thread:** TypeScript node stall after a backend crash (enterprise-release thread)
- **Commit / branch / PR:** 23c980730b0bc2a7d26850d44a9a0df9e116ca23 / local/ts-crash-stall
- **Area / components under test:** gateway (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

go test ./... on this commit: the failover wait's re-plan pause starts at 5 ms and doubles to 50 ms (new TestFailoverWaitFindsAShortlyFullNodeQuickly).

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 4, failed 0, skipped 1 (packages); exit code 0; duration 102.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `23c980730b0b` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_202112Z_gateway_23c9807`
