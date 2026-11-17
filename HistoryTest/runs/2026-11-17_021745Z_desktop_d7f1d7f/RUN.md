# 2026-11-17_021745Z_desktop_d7f1d7f — Desktop core with validate overlay and removals checked

- **Date (UTC) / duration:** 2026-11-17T02:17:45Z / 0.9 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** d7f1d7f903796e15871672293145072063287543 (plus uncommitted changes) / not recorded
- **Area / components under test:** desktop (unit test)
- **Machine:** cloud container

## What was tested and why

Core fmt, clippy and tests after check_body sends overlay and save checks removed settings as empty values.

## How it was run

cargo fmt --check, cargo test, cargo clippy -D warnings in P2P-AI-Desktop/core

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 0.9 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `d7f1d7f90379` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_021745Z_desktop_d7f1d7f`
