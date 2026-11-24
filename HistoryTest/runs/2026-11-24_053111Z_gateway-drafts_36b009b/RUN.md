# 2026-11-24_053111Z_gateway-drafts_36b009b — PC local-ci on PR 636 head 36b009bd: 4 of 4 checks passed

- **Date (UTC) / duration:** 2026-11-24T05:31:11Z / not recorded
- **Requested by / task or thread:** ADR-035 build thread
- **Commit / branch / PR:** 36b009bd / 636
- **Area / components under test:** gateway-drafts (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

Local CI on the PC after the fix: flow package, drafts, flow routes, GATEWAY_FLOW_* schema.

## How it was run

scripts/local_ci.py: test-all (scripts/test-all.ps1, every component), desktop, volunteer-setup-ps1, scripts.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

All 4 checks passed. Gateway Go: internal/gateway ok in 176 s, internal/flow ok; all other components passed (18m19s for test-all).

passed 4, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

On the PC: local-ci runs automatically for PR heads.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/desktop.log`: log of the run
- `logs/scripts.log`: log of the run
- `logs/test-all.log`: log of the run
- `logs/volunteer-setup-ps1.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.json`: result file
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-24_053111Z_gateway-drafts_36b009b`
