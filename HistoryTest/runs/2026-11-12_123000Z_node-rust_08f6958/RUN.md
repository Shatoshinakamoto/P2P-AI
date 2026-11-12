# 2026-11-12_123000Z_node-rust_08f6958 — cargo test of the Rust node with the model worker on Windows (round rd16)

- **Date (UTC) / duration:** 2026-11-12T12:30:00Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** 08f6958 / not recorded
- **Area / components under test:** node-rust (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

cargo test of P2P-AI-Nodes/Rust on Windows after the model worker (#388).

## How it was run

stable-x86_64-pc-windows-gnu, MSYS2 mingw64 on PATH.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs` on 2026-11-12T12:39:50Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

145 passed, 0 failed across all test binaries (largest 56 tests, 18.6 s), rc=0.

passed 145, failed 0, skipped not counted.

## Failures and analysis

none

## Verdict: pass

all tests passed

## How to reproduce

Check out commit `08f6958` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/rust/rd16-cargo.log`: log of the run
- `logs/rust/rd16-env.log`: log of the run
- `logs/rust/rd16-sha.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_123000Z_node-rust_08f6958`
