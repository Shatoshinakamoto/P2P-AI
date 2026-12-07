# 2026-12-07_035950Z_gateway_2c54223 — NR-15: fit-card routing (opt-in) and the fit policy in engine-replay

- **Date (UTC) / duration:** 2026-12-07T03:59:50Z / 144.1 s
- **Requested by / task or thread:** thread: Restructure P2P-AI network for NEXUS nodes
- **Commit / branch / PR:** 2c5422377461c06f442c8e076eb65f0d887ff031 (plus uncommitted changes) / not recorded
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

fit_routing.go: strict fit_card parsing, per-(node, model) measurement in Release, GATEWAY_FIT_ROUTING=on orders each tier by predicted completion time, measurement replaces cards after 3 jobs and discounts overstated cards at once, admin view keeps claimed and measured apart; engine-replay gains the fit policy and the P2P-AI/08 falsifier (2 Ollama + 2 slower NEXUS nodes: fit beats label routing on p95); full gateway and syncfabric suites

## How it was run

go vet ./internal/gateway ./internal/syncfabric ./cmd/engine-replay; go test -count=1 ./internal/gateway ./internal/syncfabric

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 2, failed 0, skipped 0 (packages); exit code 0; duration 144.1 s.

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

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_035950Z_gateway_2c54223`
