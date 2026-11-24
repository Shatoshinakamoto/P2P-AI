# 2026-11-24_050721Z_gateway-drafts_c667225 — full gateway module, cloud, after adding GATEWAY_FLOW_* to the admin schema

- **Date (UTC) / duration:** 2026-11-24T05:07:21Z / not recorded
- **Requested by / task or thread:** ADR-035 build thread
- **Commit / branch / PR:** c6672258 / 636
- **Area / components under test:** gateway-drafts (unit test)
- **Machine:** cloud container

## What was tested and why

Full gateway module after the fix: drafts, flow routes, flow package and every existing test.

## How it was run

go test -count=1 ./... in P2P-AI-Gateways/Go (working tree = this commit plus the admin_ui.go and drafts_test.go fixes committed next).

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

All 6 tested packages ok. The PC run (Windows) follows through local-ci on the pushed head.

passed 6, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

cd P2P-AI-Gateways/Go; go test -count=1 ./...

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/gw-full2.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-24_050721Z_gateway-drafts_c667225`
