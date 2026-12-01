# 2026-12-01_010431Z_p3-pc-local-ci_ee7b6ca — local-ci on the owner's PC for PR 643 head ee7b6ca0

- **Date (UTC) / duration:** 2026-12-01T01:04:31Z / not recorded
- **Requested by / task or thread:** Claude
- **Commit / branch / PR:** ee7b6ca0 / PR 643
- **Area / components under test:** p3-pc-local-ci (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

Scheduled local checks (test-all, desktop, volunteer-setup-ps1, scripts) on the P3a commit

## How it was run

PC scheduled task 'P2P-AI local checks' (scripts/local_ci.py once); commit statuses local-ci/*

Only a written report of this run is available here: the raw logs are not in this folder.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

test-all pass (17m29s); volunteer-setup-ps1 pass; scripts pass; desktop FAIL: 22/23 node tests, 'ADR-037 P2: the container engine sits right after the role' got group 'role'

passed 3, failed 1, skipped not counted.

## Failures and analysis

desktop: node-role option was placed in the role group, so layout() returned the role group first. Fixed in 573b6eae (see the desktop-options-fix run).

## Verdict: fail

No reason recorded.

## How to reproduce

Check out commit `ee7b6ca0` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-01_010431Z_p3-pc-local-ci_ee7b6ca`
