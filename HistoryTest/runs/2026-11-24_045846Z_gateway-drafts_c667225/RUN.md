# 2026-11-24_045846Z_gateway-drafts_c667225 — PC local-ci on PR 636 head c6672258: test-all failed in Gateway Go

- **Date (UTC) / duration:** 2026-11-24T04:58:46Z / not recorded
- **Requested by / task or thread:** ADR-035 build thread
- **Commit / branch / PR:** c6672258 / 636
- **Area / components under test:** gateway-drafts (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

Local CI on the PC for the flow package, drafts and flow routes (test-all: every component suite).

## How it was run

scripts/local_ci.py check test-all (scripts/test-all.ps1) on Windows.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Gateway Go failed, so later steps did not run. scripts, desktop and volunteer-setup-ps1 checks passed.

passed 3, failed 1, skipped not counted.

## Failures and analysis

TestConfigSchemaMatchesConfig (7 GATEWAY_FLOW_* keys missing from the admin config schema); TestDraftLimitsTamperAndPersistence (test expected 429, gateway returns 409 limit_reached). Both fixed in 36b009bd.

## Verdict: fail

No reason recorded.

## How to reproduce

On the PC: local-ci runs automatically for PR heads; locally: cd P2P-AI-Gateways/Go; go test ./...

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/test-all.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.json`: result file
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-24_045846Z_gateway-drafts_c667225`
