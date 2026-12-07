# 2026-12-07_034819Z_gateway_5670c1a — NR-14: engine routing shadow mode and offline replay

- **Date (UTC) / duration:** 2026-12-07T03:48:19Z / 141.3 s
- **Requested by / task or thread:** thread: Restructure P2P-AI network for NEXUS nodes
- **Commit / branch / PR:** 5670c1a1ad77a8b829bc752da4a6490c04fc40bc (plus uncommitted changes) / not recorded
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

GATEWAY_ENGINE_ROUTING=shadow routes as off and records what auto would do (counters, 0600 JSONL trace with counts only, 64 MiB cap); engine_replay.go + cmd/engine-replay compare off vs auto on a trace and fleet, with an EV-1 threshold proposal checked on a held-out tail; full gateway and syncfabric suites; plus engine-replay on a synthetic 200-request fixture (one Ollama and one NEXUS node; numbers are illustrative, not measurements)

## How it was run

go vet ./internal/gateway ./internal/syncfabric ./cmd/engine-replay; go test -count=1 ./internal/gateway ./internal/syncfabric; go run ./cmd/engine-replay on the fixture

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 2, failed 0, skipped 0 (packages); exit code 0; duration 141.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cd P2P-AI-Gateways/Go && go vet ./internal/gateway ./cmd/engine-replay && go test -count=1 ./internal/gateway ./internal/syncfabric

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_034819Z_gateway_5670c1a`
