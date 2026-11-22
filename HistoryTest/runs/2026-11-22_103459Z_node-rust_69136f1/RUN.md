# 2026-11-22_103459Z_node-rust_69136f1 — Rust node tests after url 2.5.9 bump

- **Date (UTC) / duration:** 2026-11-22T10:34:59Z / 60.7 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 69136f113e0609f33a0c8fa7cfbf6aaa2e629010 / not recorded
- **Area / components under test:** node-rust (unit test)
- **Machine:** cloud container

## What was tested and why

Rust node test suite after the url 2.5.8 -> 2.5.9 lockfile bump for RUSTSEC-2026-0592

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 60.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `69136f113e06` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-22_103459Z_node-rust_69136f1`
