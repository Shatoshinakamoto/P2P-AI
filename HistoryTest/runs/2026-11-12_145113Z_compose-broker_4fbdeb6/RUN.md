# 2026-11-12_145113Z_compose-broker_4fbdeb6 — Go gateway suite with the compose policy change

- **Date (UTC) / duration:** 2026-11-12T14:51:13Z / 160.9 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 4fbdeb6aaf0e75c00d2ccc59a907b86542297f34 / claude/project-thread-zbymsc
- **Area / components under test:** compose-broker (unit test)
- **Machine:** cloud container

## What was tested and why

The whole Go gateway suite with the race detector, after the compose allow-list keeps its own no-new-privileges entry (idempotent sanitizer, needed by the broker's second check).

## How it was run

go test -race -count=1 ./... in P2P-AI-Gateways/Go, Go 1.27.4.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 4, failed 0, skipped 1 (packages); exit code 0; duration 160.9 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `4fbdeb6aaf0e` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_145113Z_compose-broker_4fbdeb6`
