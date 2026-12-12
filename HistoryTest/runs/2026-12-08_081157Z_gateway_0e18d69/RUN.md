# 2026-12-08_081157Z_gateway_0e18d69 — Agent guardrail (NR-20) and project licence view

- **Date (UTC) / duration:** 2026-12-08T08:11:57Z / 156.0 s
- **Requested by / task or thread:** thread: Restructure P2P-AI network for NEXUS nodes
- **Commit / branch / PR:** 0e18d6909a3186c44d30389a0593de32a8ff4318 (plus uncommitted changes) / not recorded
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

internal/guardrail Go port (nexus-engine vectors), GATEWAY_AGENT_GUARDRAIL wiring in agent runs, GET /v1/projects/{id}/licence; whole gateway module so nothing else broke

## How it was run

go vet + go test ./... in P2P-AI-Gateways/Go

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 10, failed 0, skipped 4 (packages); exit code 0; duration 156.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cd P2P-AI-Gateways/Go && go vet ./... && go test -count=1 ./...

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-08_081157Z_gateway_0e18d69`
