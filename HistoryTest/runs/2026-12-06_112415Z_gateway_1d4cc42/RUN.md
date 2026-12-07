# 2026-12-06_112415Z_gateway_1d4cc42 — Go gateway package after P11-1/P11-2 (run affinity, long-context heaviness)

- **Date (UTC) / duration:** 2026-12-06T11:24:15Z / 129.2 s
- **Requested by / task or thread:** thread: Brainstorm and audit P2P-AI architecture (P11)
- **Commit / branch / PR:** 1d4cc424bb274f2473f0d24e826c54430b4f6ac3 / claude/project-thread-vvj6e2
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

Whole Go gateway package (go vet + go test) after adding run_affinity.go and the heaviness fix; new tests in run_affinity_test.go cover affinity ordering inside a tier, busy-node fail-safe, hostile durations, the bounded map and the config switch.

## How it was run

cd P2P-AI-Gateways/Go && go vet ./internal/gateway && go test -count=1 ./internal/gateway (Go 1.27.4, cloud container)

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 1, failed 0, skipped 0 (packages); exit code 0; duration 129.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cd P2P-AI-Gateways/Go && go test -count=1 ./internal/gateway

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-06_112415Z_gateway_1d4cc42`
