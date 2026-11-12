# 2026-11-12_015711Z_node-rust_558627b — Rust node: all tests after the hardware tool time limit

- **Date (UTC) / duration:** 2026-11-12T01:57:11Z / 12.4 s
- **Requested by / task or thread:** Design idle-time network self-training
- **Commit / branch / PR:** 558627bd90fbb90bc563f90f01bd1e2af36af185 / not recorded
- **Area / components under test:** node-rust (unit test)
- **Machine:** cloud container

## What was tested and why

cargo test --locked for the Rust node after run_tool got its 5 s limit, output bound and null stdin/stderr (new tests/tools.rs, 8 tests on Unix).

## How it was run

cargo test --locked in P2P-AI-Nodes/Rust on the cloud runner (Linux).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 12.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `558627bd90fb` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_015711Z_node-rust_558627b`
