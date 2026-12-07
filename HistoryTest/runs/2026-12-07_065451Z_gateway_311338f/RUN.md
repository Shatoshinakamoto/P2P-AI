# 2026-12-07_065451Z_gateway_311338f — NR-15 host bandwidth budget (fit_host.go) + Go node fit_host

- **Date (UTC) / duration:** 2026-12-07T06:54:51Z / 215.7 s
- **Requested by / task or thread:** thread: Restructure P2P-AI network for NEXUS nodes
- **Commit / branch / PR:** 311338f392997c6c1a910191f86c00978c4afa8f (plus uncommitted changes) / not recorded
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

Gateway: host id parsing, address binding, host-shared wait reorders, attach sets FitHost; full Go suite + vet. Node: FitHostID setting + full node suite + vet.

## How it was run

go vet + go test in P2P-AI-Gateways/Go and P2P-AI-Nodes/Go

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 4, failed 0, skipped 0 (tests); exit code 0; duration 215.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cd P2P-AI-Gateways/Go && go vet ./... && go test -count=1 ./... ; cd ../../P2P-AI-Nodes/Go && go vet ./... && go test -count=1 ./...

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_065451Z_gateway_311338f`
