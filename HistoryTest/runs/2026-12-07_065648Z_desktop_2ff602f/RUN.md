# 2026-12-07_065648Z_desktop_2ff602f — Desktop core + app (tsc, node tests, Tauri) on 665 merged with main

- **Date (UTC) / duration:** 2026-12-07T06:56:48Z / 168.1 s
- **Requested by / task or thread:** claude
- **Commit / branch / PR:** 2ff602fc8e2d21adae6e5bebc7c34be08b56b4b8 / PR-665
- **Area / components under test:** desktop (unit test)
- **Machine:** cloud container

## What was tested and why

core fmt/clippy/tests, app tsc/tests, src-tauri fmt/clippy/tests

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 46, failed 0, skipped 0 (packages); exit code 0; duration 168.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `2ff602fc8e2d` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_065648Z_desktop_2ff602f`
