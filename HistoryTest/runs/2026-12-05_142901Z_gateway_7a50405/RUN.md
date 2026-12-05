# 2026-12-05_142901Z_gateway_7a50405 — syncfabric package tests (NR-11): HLC, CRDT convergence fuzz, Merkle diff, signed envelopes

- **Date (UTC) / duration:** 2026-12-05T14:29:01Z / 0.6 s
- **Requested by / task or thread:** thread: Restructure P2P-AI network for NEXUS nodes
- **Commit / branch / PR:** 7a504054752f029854f3b44bbacec8487cc4e88f / not recorded
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

Unit and property tests of P2P-AI-Gateways/Go/internal/syncfabric: HLC ordering and skew refusal; 10 seeds x 1000 ops over 3 replicas merged in random orders with duplicates; idempotence; claim race; OR-Set add-wins and caps; Merkle diff exactness; envelope tamper, replay, membership and size.

## How it was run

go test -v ./internal/syncfabric -count=1, Go 1.27.4, cloud container

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 6, failed 0, skipped 0 (tests); exit code 0; duration 0.6 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cd P2P-AI-Gateways/Go && go test -v ./internal/syncfabric -count=1

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-05_142901Z_gateway_7a50405`
