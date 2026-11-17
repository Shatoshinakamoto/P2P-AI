# 2026-11-17_062139Z_desktop_17b2e9e-2 — PC re-run of the desktop tests with the deploy folder

- **Date (UTC) / duration:** 2026-11-17T06:21:39Z / not recorded
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 17b2e9e / PR #533
- **Area / components under test:** desktop (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

The tests that failed in the dk19 build only because deploy/volunteer was missing, re-run with that folder.

## How it was run

dk19b-test.cmd run hidden on the PC (deploy tarball SHA-256 in the log)

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Model/view tests 16 pass 0 fail; core clippy 0; core tests all ok (33 unit tests plus the integration suites, live tests ignored); shell tests 4 passed. All exit codes 0.

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Check out commit `17b2e9e` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/dk19b.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_062139Z_desktop_17b2e9e-2`
