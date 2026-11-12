# 2026-11-12_081139Z_node-rust_7642d6c — Rust node run inputs by reference

- **Date (UTC) / duration:** 2026-11-12T08:11:39Z / 12.2 s
- **Requested by / task or thread:** Build platform roadmap phases 2 to 7
- **Commit / branch / PR:** 7642d6c43a8921c2324594edf4619d0de53cd842 / claude/project-thread-gz8gbn
- **Area / components under test:** node-rust (unit test)
- **Machine:** cloud container

## What was tested and why

Rust node test suite incl. inputs_v1 download, checks, retries, refusals

## How it was run

cargo test (all targets) in the cloud container

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 12.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `7642d6c43a89` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_081139Z_node-rust_7642d6c`
