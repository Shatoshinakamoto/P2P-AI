# 2026-11-17_200627Z_release_3017a96 — release.py tests after verify --images gets registry pull credentials

- **Date (UTC) / duration:** 2026-11-17T20:06:27Z / 0.4 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 3017a969ce66bc9d9ac7776823e369c1e435891b (plus uncommitted changes) / not recorded
- **Area / components under test:** release (unit test)
- **Machine:** cloud container

## What was tested and why

Unit tests for release.py incl. new VerifyImagesAuth (private GHCR packages failed verify on PC run 2)

## How it was run

python3 -m unittest scripts/test_release.py

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 41, failed 0, skipped 0; exit code 0; duration 0.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `3017a969ce66` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_200627Z_release_3017a96`
