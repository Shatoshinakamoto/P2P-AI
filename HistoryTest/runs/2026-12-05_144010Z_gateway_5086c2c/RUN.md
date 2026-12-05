# 2026-12-05_144010Z_gateway_5086c2c — Gateway go vet + full suite after NR-6 run shard stickiness

- **Date (UTC) / duration:** 2026-12-05T14:40:10Z / 148.4 s
- **Requested by / task or thread:** thread: Restructure P2P-AI network for NEXUS nodes
- **Commit / branch / PR:** 5086c2cc6712d52a0a3716a42335f7ddfcd95a0c / not recorded
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

Full gateway suite after adding home-shard stickiness for agent runs (TestRunShardStickiness).

## How it was run

go vet ./... && go test ./... -count=1, Go 1.27.4, cloud container

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 8, failed 0, skipped 2 (packages); exit code 0; duration 148.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cd P2P-AI-Gateways/Go && go vet ./... && go test ./... -count=1

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-05_144010Z_gateway_5086c2c`
