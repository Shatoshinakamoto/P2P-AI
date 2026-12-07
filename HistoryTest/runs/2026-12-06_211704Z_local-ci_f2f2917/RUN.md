# 2026-12-06_211704Z_local-ci_f2f2917 — PC local-ci on PR 664 (M3b-M3d): test-all timing failures under load

- **Date (UTC) / duration:** 2026-12-06T21:17:04Z / not recorded
- **Requested by / task or thread:** Pheonix
- **Commit / branch / PR:** f2f29170c7378d95b59dc3e8e9e72cc0af6e0380 / PR 664
- **Area / components under test:** local-ci (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

local-ci pass on Pheonix's PC for PR 664: test-all, desktop, volunteer-setup-ps1, scripts

## How it was run

scheduled local_ci.py pass on the PC (Windows)

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 3, failed 1, skipped not counted.

## Failures and analysis

test-all: 4 gateway timing tests outside this PR failed (two Redis timeouts, a 429 from the polling loop in TestTrustAutoProvision, the real go checker in TestDiagnosticsScriptWithRealTools) while the desktop check ran alongside; the slot code only runs in dev-orchestrator role. The manual re-run passed (230446Z).

## Verdict: fail

No reason recorded.

## How to reproduce

Check out commit `f2f29170c737` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/fail-211704Z.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-06_211704Z_local-ci_f2f2917`
