# 2026-12-08_105811Z_gateway_58df9f7 — served_model_engine on chat answers (HX-12/I8a)

- **Date (UTC) / duration:** 2026-12-08T10:58:11Z / 148.6 s
- **Requested by / task or thread:** thread: Restructure P2P-AI network for NEXUS nodes
- **Commit / branch / PR:** 58df9f76e9b187a18e89a7897a9be786c22530f7 (plus uncommitted changes) / not recorded
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

served_engine.go: engine kind on non-stream bodies and the last stream chunk for OpenAI and Ollama APIs, ollama and nexus-proxy nodes; whole gateway module

## How it was run

go vet + go test ./... in P2P-AI-Gateways/Go

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 10, failed 0, skipped 4 (packages); exit code 0; duration 148.6 s.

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

Check this folder: `python3 scripts/history_test.py verify 2026-12-08_105811Z_gateway_58df9f7`
