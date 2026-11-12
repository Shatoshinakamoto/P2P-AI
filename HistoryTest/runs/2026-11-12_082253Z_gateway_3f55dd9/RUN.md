# 2026-11-12_082253Z_gateway_3f55dd9 — Go gateway unit tests for the load-test branch (full-node failover fix) on current main

- **Date (UTC) / duration:** 2026-11-12T08:22:53Z / 163.3 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 3f55dd92c6986ac3ec2b6b87ec8fce2af5eaa56b / claude/project-thread-zbymsc
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

Cloud check before opening the PR for local/load-test (made on the PC by the enterprise-gaps thread) merged onto main 8a069dd: the whole Go gateway module, incl. node_busy_test.go for the fix that lets full nodes fail over instead of being quarantined.

## How it was run

cd P2P-AI-Gateways/Go; go vet ./...; GOOS=windows go vet ./...; go test ./... -race -count=1 (Go 1.27.4, cloud Linux)

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 4, failed 0, skipped 1 (packages); exit code 0; duration 163.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `3f55dd92c698` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_082253Z_gateway_3f55dd9`
