# 2026-12-07_225556Z_gateway_0016d9b — NR-15 signed fit cards (gateway + Go node)

- **Date (UTC) / duration:** 2026-12-07T22:55:56Z / 203.8 s
- **Requested by / task or thread:** thread: Restructure P2P-AI network for NEXUS nodes
- **Commit / branch / PR:** 0016d9bbe32b7b9cea1c262eca62f8104c67ff81 (plus uncommitted changes) / not recorded
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

fit_signed.go on gateway and node: nexus-engine sample card verifies with its pinned test key, refusals, attach-level apply, full gateway and node suites

## How it was run

go vet + go test -count=1 for internal/gateway and internal/node

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 2, failed 0, skipped 0 (packages); exit code 0; duration 203.8 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

(cd P2P-AI-Gateways/Go && go vet ./internal/gateway/ && go test -count=1 ./internal/gateway/) && (cd P2P-AI-Nodes/Go && go vet ./internal/node/ && go test -count=1 ./internal/node/)

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_225556Z_gateway_0016d9b`
