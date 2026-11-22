# 2026-11-22_014357Z_desktop_fe64748 — Desktop app core and view with the new accounts-homes option

- **Date (UTC) / duration:** 2026-11-22T01:43:57Z / 1.5 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** fe64748f73aaf721a95babc8593173c0f6a6080f / not recorded
- **Area / components under test:** desktop (unit test)
- **Machine:** cloud container

## What was tested and why

cargo test of the desktop core and node --test of the view, which read deploy/volunteer/options.json

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 19, failed 0, skipped 0 (packages); exit code 0; duration 1.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `fe64748f73aa` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-22_014357Z_desktop_fe64748`
