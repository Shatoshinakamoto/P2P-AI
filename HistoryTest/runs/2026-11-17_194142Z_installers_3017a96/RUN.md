# 2026-11-17_194142Z_installers_3017a96 — PC release run 2: all installers built and signed; images published, registry verify failed on auth

- **Date (UTC) / duration:** 2026-11-17T19:41:42Z / not recorded
- **Requested by / task or thread:** Ship signed installers and releases
- **Commit / branch / PR:** 3017a969 / 594
- **Area / components under test:** installers (build test)
- **Machine:** user PC (Windows)

## What was tested and why

Rerun after the IDE notices fix: build, sign, publish (test prefix, linux/amd64+arm64)

## How it was run

release-pc.ps1 -Stage build|sign|publish -AllowDirty -FromEnv

Only a written report of this run is available here: the raw logs are not in this folder.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 2, failed 1, skipped not counted.

## Failures and analysis

verify --images: UNAUTHORIZED pulling private GHCR packages

## Verdict: partial

No reason recorded.

## How to reproduce

Check out commit `3017a969` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/pc-run2.txt`: result file
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_194142Z_installers_3017a96`
