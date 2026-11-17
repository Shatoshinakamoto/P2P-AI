# 2026-11-17_201200Z_release_32ae35c — PC: verify --images of the multi-arch GHCR test release passes

- **Date (UTC) / duration:** 2026-11-17T20:12:00Z / not recorded
- **Requested by / task or thread:** Ship signed installers and releases
- **Commit / branch / PR:** 32ae35c7 / 594
- **Area / components under test:** release (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

Registry verify of the signed multi-arch test images (gateway, node-go; amd64+arm64) after the two verify fixes

## How it was run

REGISTRY_USERNAME/REGISTRY_PASSWORD from the user env for this process only; release.py verify --images

Only a written report of this run is available here: the raw logs are not in this folder.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 17, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Check out commit `32ae35c7` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- `results/verify4.txt`: result file

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_201200Z_release_32ae35c`
