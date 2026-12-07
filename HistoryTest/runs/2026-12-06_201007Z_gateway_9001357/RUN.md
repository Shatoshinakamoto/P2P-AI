# 2026-12-06_201007Z_gateway_9001357 — Gateway package after merging main (M3a) into PR 662

- **Date (UTC) / duration:** 2026-12-06T20:10:07Z / not recorded
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 900135752e888a245cce95f1893013bfd8ad2b6b / PR 662
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

go vet and go test of internal/gateway, plus setup_bundle check, after the main merge

## How it was run

cd P2P-AI-Gateways/Go && go vet ./internal/gateway/ && go test ./internal/gateway/; python3 -I scripts/setup_bundle.py check

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

go vet clean; ok internal/gateway 127.999s; setup_bundle list is current

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Check out commit `900135752e88` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/cloud.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-06_201007Z_gateway_9001357`
