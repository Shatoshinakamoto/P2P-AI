# 2026-11-21_210220Z_node-rust_20652bb — Rust node full suite after the Windows read time-out fix

- **Date (UTC) / duration:** 2026-11-21T21:02:20Z / 22.2 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 20652bb7bb271fc9c0c043a560315869d6a820a5 / not recorded
- **Area / components under test:** node-rust (unit test)
- **Machine:** cloud container

## What was tested and why

Full cargo test of the Rust node after matching read time-outs by io error kind (the PC run of PR 614 failed 4 status_timeout tests on Windows)

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 22.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `20652bb7bb27` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_210220Z_node-rust_20652bb`
