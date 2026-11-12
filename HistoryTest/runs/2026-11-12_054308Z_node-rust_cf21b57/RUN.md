# 2026-11-12_054308Z_node-rust_cf21b57 — Rust node: all tests after the Windows stop fix

- **Date (UTC) / duration:** 2026-11-12T05:43:08Z / 12.6 s
- **Requested by / task or thread:** Design idle-time network self-training
- **Commit / branch / PR:** cf21b572a9a074a38b7c36bc9770cfb8c05e1e3d / not recorded
- **Area / components under test:** node-rust (unit test)
- **Machine:** cloud container

## What was tested and why

All Rust node tests after the 100 ms read timeout moved onto the handle that reads, below TLS.

## How it was run

cargo test --locked --offline in P2P-AI-Nodes/Rust, Linux; the last line sums the test result lines.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 12.6 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `cf21b572a9a0` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_054308Z_node-rust_cf21b57`
