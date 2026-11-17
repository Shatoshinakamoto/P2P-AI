# 2026-11-17_062139Z_desktop_17b2e9e — PC build and tests of the desktop app with federation controls (source bundle without deploy folder)

- **Date (UTC) / duration:** 2026-11-17T06:21:39Z / not recorded
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 17b2e9e / PR #533
- **Area / components under test:** desktop (build test)
- **Machine:** user PC (Windows)

## What was tested and why

Windows build of the desktop app at 17b2e9e: npm ci, typecheck, model/view tests, npm audit, core and shell clippy and tests, release build.

## How it was run

dk19-build.cmd run hidden on the PC from a source tarball (SHA-256 in the log)

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

npm-ci 0, check 0, audit 0, shell clippy 0, release 0 (p2p-desktop.exe 14,653,952 bytes). Model/view tests exit 1, core clippy/test exit 101 and shell test exit 101.

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

Every failure was a missing file from deploy/volunteer (options.json, compose.yml), which the source tarball left out. Re-run with that folder in the next run (dk19b): all pass.

## Verdict: partial

No reason recorded.

## How to reproduce

Check out commit `17b2e9e` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/dk19.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_062139Z_desktop_17b2e9e`
