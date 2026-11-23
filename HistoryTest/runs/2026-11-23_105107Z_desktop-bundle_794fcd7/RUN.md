# 2026-11-23_105107Z_desktop-bundle_794fcd7 — Core tests and bundle list check after merging main

- **Date (UTC) / duration:** 2026-11-23T10:51:07Z / 1.9 s
- **Requested by / task or thread:** Bundle compose files into the volunteer app
- **Commit / branch / PR:** 794fcd746ff9080ecb3c10215fd64f227fdded51 / 632
- **Area / components under test:** desktop-bundle (unit test)
- **Machine:** cloud container

## What was tested and why

After merging main into the bundled-setup branch (new Go gateway files, account commands), the bundle list must be current and the core crate must still pass.

## How it was run

setup_bundle.py check, then cargo test in P2P-AI-Desktop/core

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 1.9 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `794fcd746ff9` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_105107Z_desktop-bundle_794fcd7`
