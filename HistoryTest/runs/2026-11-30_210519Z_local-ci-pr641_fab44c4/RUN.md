# 2026-11-30_210519Z_local-ci-pr641_fab44c4 — PC local-ci on PR 641 (ADR-037 P2)

- **Date (UTC) / duration:** 2026-11-30T21:05:19Z / not recorded
- **Requested by / task or thread:** thread: Plan desktop app config and gateway sandbox sharing
- **Commit / branch / PR:** fab44c41747a620067ef7cc8261ba7be274acfec / 641
- **Area / components under test:** local-ci-pr641 (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

The owner's PC local-ci checks on the PR head: test-all (Windows component suite), desktop (core + app incl. UI smoke), volunteer-setup-ps1, scripts.

## How it was run

scripts/local_ci.py scheduled task on the PC; results read from the GitHub commit statuses local-ci/*.

Only a written report of this run is available here: the raw logs are not in this folder.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

local-ci 4 of 4 checks passed: test-all 2 steps 11m54s, desktop 8 steps 3m04s, volunteer-setup-ps1 1 step 11s, scripts 1 step 5s (statuses 2026-11-30 20:36-20:40Z).

passed 4, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

All four checks green on the PR head.

## How to reproduce

Run python scripts/local_ci.py on the PC against PR 641.

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-30_210519Z_local-ci-pr641_fab44c4`
