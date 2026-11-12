# 2026-11-12_100000Z_gateway_a3417ab — Windows go test of gateway and federation-hub (round rd10)

- **Date (UTC) / duration:** 2026-11-12T10:00:00Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** a3417ab / not recorded
- **Area / components under test:** gateway (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

Go unit tests of the gateway module on Windows at main a3417ab.

## How it was run

go test ./... in P2P-AI-Gateway from the rd10 bundle clone, Go 1.27.3 host.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs` on 2026-11-12T10:18:51Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

All packages ok (internal/gateway 85.9s), rc=0.

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

none

## Verdict: pass

all packages ok, exit code 0

## How to reproduce

Check out commit `a3417ab` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/gw/rd10-env.log`: log of the run
- `logs/gw/rd10-gw-go.log`: log of the run
- `logs/gw/rd10-hash.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_100000Z_gateway_a3417ab`
