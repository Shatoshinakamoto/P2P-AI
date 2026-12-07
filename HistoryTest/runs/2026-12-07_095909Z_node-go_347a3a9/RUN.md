# 2026-12-07_095909Z_node-go_347a3a9 — Go node + p2pegress: NAT-ed hubs as extra upstreams (ADR-039 follow-up)

- **Date (UTC) / duration:** 2026-12-07T09:59:09Z / 54.7 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 347a3a910ff5d1f1399ebba64f5d6a705812c1bd / not recorded
- **Area / components under test:** node-go (unit test)
- **Machine:** cloud container

## What was tested and why

gofmt, go vet and go test ./... of the Go node module, incl. p2pegress TestGatewayModeReachExtra and the punch-only Dev-Orchestrator pick lines

## How it was run

cd P2P-AI-Nodes/Go && gofmt -l ./internal ./cmd; go vet ./...; go test -count=1 ./...

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 16, failed 0, skipped 7 (packages); exit code 0; duration 54.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `347a3a910ff5` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_095909Z_node-go_347a3a9`
