# 2026-12-07_065050Z_gateway_cc0306c — P11-4 + P11-8 rebased on main after PR 662

- **Date (UTC) / duration:** 2026-12-07T06:50:50Z / not recorded
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** cc0306cacbed396ffe5e736ebaa9b9f7a2ced6e0 / not recorded
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

go vet and the gateway package incl. ladder_index_test.go and run_bonus_test.go

## How it was run

cd P2P-AI-Gateways/Go && go vet ./... && go test ./internal/gateway/

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

vet clean; ok internal/gateway 132.767s

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Check out commit `cc0306cacbed` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/p11b.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_065050Z_gateway_cc0306c`
