# 2026-11-12_001119Z_node-rust_a7228ca — Rust node type check and clippy for Windows (code and tests), incl. the self-training Windows calls

- **Date (UTC) / duration:** 2026-11-12T00:11:19Z / 11.1 s
- **Requested by / task or thread:** Design idle-time network self-training
- **Commit / branch / PR:** a7228cac6a15e873d317a3389f397e629cd453b1 / claude/project-thread-wray30
- **Area / components under test:** node-rust (build test)
- **Machine:** cloud container

## What was tested and why

The Rust node's Windows-only code (GetSystemPowerStatus, GetTickCount64, GetLastInputInfo, GetLocalTime in src/selftrain.rs) cannot run in the Linux cloud container. This run type-checks the crate with every test target for x86_64-pc-windows-gnu so that a Windows build at least compiles; it runs nothing on Windows.

## How it was run

rustup target add x86_64-pc-windows-gnu (rust-std only), then artifacts/windows_check.sh: cargo check --locked --target x86_64-pc-windows-gnu --all-targets with an empty build-script override for ring (its C part is only linked, and check links nothing; no MinGW compiler is installed), then cargo clippy for the same target, warnings counted. Empty cache folder in the scratchpad.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 11.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `a7228cac6a15` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/windows_check.sh`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_001119Z_node-rust_a7228ca`
