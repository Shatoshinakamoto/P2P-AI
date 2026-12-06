# 2026-12-06_110109Z_local-ci_58215d0 — PC local-ci on PR 660 (M3a): test-all timed out under load

- **Date (UTC) / duration:** 2026-12-06T11:01:09Z / not recorded
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 58215d0397e060ceca7fe7adb93369926dd3ee0d / PR 660
- **Area / components under test:** local-ci (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

local-ci pass on Pheonix's PC for PR 660: test-all, desktop, volunteer-setup-ps1, scripts

## How it was run

scheduled local_ci.py pass on the PC (Windows)

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 3, failed 1, skipped not counted.

## Failures and analysis

test-all: Go internal/gateway hit the 10-minute go test timeout (607.8 s) and TestSharedRegistryAcrossReplicas got a 503 from local Redis, both under heavy PC load (main's own desktop check timed out the same hour); the re-run passed in 208.9 s

## Verdict: fail

No reason recorded.

## How to reproduce

python scripts\local_ci.py once --repo Shatoshinakamoto/P2P-AI --sha 58215d0397e060ceca7fe7adb93369926dd3ee0d --force

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/fail-110109Z.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-06_110109Z_local-ci_58215d0`
