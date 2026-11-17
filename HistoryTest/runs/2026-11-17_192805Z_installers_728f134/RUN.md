# 2026-11-17_192805Z_installers_728f134 — PC unattended release run: key rotated, test image deleted, desktop installers built, IDE stopped at licence gate

- **Date (UTC) / duration:** 2026-11-17T19:28:05Z / not recorded
- **Requested by / task or thread:** Ship signed installers and releases
- **Commit / branch / PR:** 728f1348 / 594
- **Area / components under test:** installers (build test)
- **Machine:** user PC (Windows)

## What was tested and why

First unattended run of release-pc.ps1 -FromEnv on the operator PC: rotate-key, delete-test-images, build (desktop+IDE, Windows+Linux), sign, publish.

## How it was run

powershell -File scripts\release-pc.ps1 -Stage <stage> -FromEnv [-AllowDirty] -Root <rel-apps>; secrets from user env vars, never printed

Only a written report of this run is available here: the raw logs are not in this folder.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 4, failed 1, skipped not counted.

## Failures and analysis

IDE licence gate: THIRD-PARTY-NOTICES.txt stale after the I5c/I5d crates; sign and publish not reached

## Verdict: partial

No reason recorded.

## How to reproduce

Check out commit `728f1348` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/pc-run-results.txt`: result file
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_192805Z_installers_728f134`
