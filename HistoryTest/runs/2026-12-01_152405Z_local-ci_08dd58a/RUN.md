# 2026-12-01_152405Z_local-ci_08dd58a — PC local-ci for PR 649 (ADR-039 M0) at 08dd58ad

- **Date (UTC) / duration:** 2026-12-01T15:24:05Z / 3967.0 s
- **Requested by / task or thread:** Plan multi-gateway nodes and orchestrators / M0
- **Commit / branch / PR:** 08dd58adb0accdd52619675c8211aed5534e0b15 / 649
- **Area / components under test:** local-ci (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

Windows PC local checks (test-all, desktop, volunteer-setup-ps1, scripts) for PR 649 before merge

## How it was run

Scheduled task 'P2P-AI local checks' (local-ci) on the Windows PC; summary.json copied from the run folder

Only a written report of this run is available here: the raw logs are not in this folder.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 4, failed 0, skipped not counted; duration 3967.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Check out commit `08dd58adb0ac` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.json`: result file
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-01_152405Z_local-ci_08dd58a`
