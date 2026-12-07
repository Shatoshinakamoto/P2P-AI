# 2026-12-07_050011Z_gateway_4d7b434 — Master grant vector from the Private master verified by the Go gateway

- **Date (UTC) / duration:** 2026-12-07T05:00:11Z / 142.5 s
- **Requested by / task or thread:** thread: Restructure P2P-AI network for NEXUS nodes
- **Commit / branch / PR:** 4d7b434981e15d86f08ad06bed4008204870d08f (plus uncommitted changes) / not recorded
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

NR-13 RS-2b cross-check: a grant and signed request made by the Private master code (fe672eb) are accepted by the Go gateway as admin_propose; replay, changed body and expired time refused. Full gateway suite and go vet.

## How it was run

go vet + targeted MasterGrant tests + full go test in P2P-AI-Gateways/Go

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 4, failed 0, skipped 0 (tests); exit code 0; duration 142.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cd P2P-AI-Gateways/Go && go vet ./... && go test -count=1 -v -run MasterGrant ./internal/gateway/ && go test -count=1 ./...

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_050011Z_gateway_4d7b434`
