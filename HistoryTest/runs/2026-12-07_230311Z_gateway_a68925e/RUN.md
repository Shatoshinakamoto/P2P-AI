# 2026-12-07_230311Z_gateway_a68925e — NR-15 signed card model-hash match

- **Date (UTC) / duration:** 2026-12-07T23:03:11Z / 142.9 s
- **Requested by / task or thread:** thread: Restructure P2P-AI network for NEXUS nodes
- **Commit / branch / PR:** a68925e0cb8b89f439fd909a0a8682376e50aa77 (plus uncommitted changes) / not recorded
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

GATEWAY_FIT_CARD_MODEL_MATCH off|report|require: card model_sha256 vs the node's reported digest; full gateway suite

## How it was run

go vet + go test -count=1 ./internal/gateway/

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 1, failed 0, skipped 0 (packages); exit code 0; duration 142.9 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cd P2P-AI-Gateways/Go && go vet ./internal/gateway/ && go test -count=1 ./internal/gateway/

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_230311Z_gateway_a68925e`
