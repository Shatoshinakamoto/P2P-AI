# 2026-12-01_021005Z_p3-pc-local-ci_2d462eb — local-ci on the owner's PC for PR 643 head 2d462eba: 4/4

- **Date (UTC) / duration:** 2026-12-01T02:10:05Z / not recorded
- **Requested by / task or thread:** Claude
- **Commit / branch / PR:** 2d462eba / PR 643
- **Area / components under test:** p3-pc-local-ci (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

Scheduled local checks (test-all, desktop, volunteer-setup-ps1, scripts) after the Windows fixes

## How it was run

PC scheduled task 'P2P-AI local checks' (scripts/local_ci.py once); commit statuses local-ci/*

Only a written report of this run is available here: the raw logs are not in this folder.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

4 of 4 passed: test-all (12m16s), desktop 8 steps (3m13s, incl. cargo clippy and node tests), volunteer-setup-ps1, scripts.

passed 4, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Check out commit `2d462eba` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-01_021005Z_p3-pc-local-ci_2d462eb`
