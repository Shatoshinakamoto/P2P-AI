# 2026-11-17_183330Z_gateway_f036dc6 — Go gateway tests after merging main into PR 592

- **Date (UTC) / duration:** 2026-11-17T18:33:30Z / 197.8 s
- **Requested by / task or thread:** Claude (housekeeping thread)
- **Commit / branch / PR:** f036dc68055bd4318cd200ac529761e6357524ad / PR #592 merged with main
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

go test -race for the whole Go module (gateway, node attach busy tests, accounts) on the PR 592 branch merged with main

## How it was run

go test -race -count=1 ./... in P2P-AI-Gateways/Go

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 5, failed 0, skipped 2 (packages); exit code 0; duration 197.8 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cd P2P-AI-Gateways/Go && go test -race -count=1 ./...

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_183330Z_gateway_f036dc6`
