# 2026-11-23_095950Z_desktop-bundle-live_14259fc — Extracted setup runs setup.sh --no-start (cloud)

- **Date (UTC) / duration:** 2026-11-23T09:59:50Z / 0.3 s
- **Requested by / task or thread:** bundle-setup-thread
- **Commit / branch / PR:** 14259fc8c38b839c95d1f5d180576789a83ef198 / claude/project-thread-owmik4
- **Area / components under test:** desktop-bundle-live (integration test)
- **Machine:** cloud container

## What was tested and why

Write the embedded files to an empty folder, run setup.sh --no-start from it, re-install and check keys/.env are untouched.

## How it was run

P2P_BUNDLE_LIVE_NO_WINDOWS=1 P2P_BUNDLE_LIVE_DIR=<tmp> cargo test --test bundle_live -- --ignored --nocapture

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 101; duration 0.3 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: invalid

The command ended with exit code 101.

## How to reproduce

Check out commit `14259fc8c38b` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_095950Z_desktop-bundle-live_14259fc`
