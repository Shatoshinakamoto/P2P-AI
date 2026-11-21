# 2026-11-21_155554Z_node-go_e2a46c4 — Go node unit tests with shared status reads (race)

- **Date (UTC) / duration:** 2026-11-21T15:55:54Z / 54.4 s
- **Requested by / task or thread:** thread:fix-gateway-heartbeat-timeout
- **Commit / branch / PR:** e2a46c404c9a3c4d587aa759e6ba01362b9ef670 / claude/project-thread-s7n6l5
- **Area / components under test:** node-go (unit test)
- **Machine:** cloud container

## What was tested and why

Go node package incl. new tests: concurrent reads share one, model change drops reuse, auto-load skips on a failed /api/ps

## How it was run

go test -race ./...

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 9, failed 0, skipped 5 (packages); exit code 0; duration 54.4 s.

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

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_155554Z_node-go_e2a46c4`
