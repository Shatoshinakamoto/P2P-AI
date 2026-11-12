# 2026-11-12_145354Z_compose-broker_4fbdeb6 — Go node module suite: broker unit tests and node forwarding

- **Date (UTC) / duration:** 2026-11-12T14:53:54Z / 49.7 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 4fbdeb6aaf0e75c00d2ccc59a907b86542297f34 (plus uncommitted changes) / claude/project-thread-zbymsc
- **Area / components under test:** compose-broker (unit test)
- **Machine:** cloud container

## What was tested and why

The whole Go node module with the race detector: composebroker (image names, plan refusals, hostile documents, request parsing, envelopes, fail-closed runner paths against a fake engine, the policy copy matches the gateway's) and node compose_client (forwarding the signed envelope unchanged, deny by default, origin and mode rules first, a broker with a network or without a usable engine refused, one test at a time, only known error codes).

## How it was run

go vet ./... and go test -race -count=1 ./... in P2P-AI-Nodes/Go, Go 1.27.4; the Docker integration tests skip here (their variables are unset).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 5, failed 0, skipped 7 (packages); exit code 0; duration 49.7 s.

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

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_145354Z_compose-broker_4fbdeb6`
