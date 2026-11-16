# 2026-11-15_173456Z_desktop_da77963 — Desktop app core: options list checks and setup argument list

- **Date (UTC) / duration:** 2026-11-15T17:34:56Z / 1.0 s
- **Requested by / task or thread:** restructure thread
- **Commit / branch / PR:** da779636698a35601e29a79de4a4e1b5f4e317b9 / desktop-core
- **Area / components under test:** desktop (unit test)
- **Machine:** cloud container

## What was tested and why

The new Rust crate P2P-AI-Desktop/core against the real deploy/volunteer/options.json: list loading and fail-closed checks, every choice value, bools, numbers, requires, second confirmation for opens, injection and option smuggling, role limits, the token as a file path only.

## How it was run

cargo fmt --check, cargo clippy --all-targets, cargo test in P2P-AI-Desktop/core (Rust 1.97.0). Dependencies checked on OSV.dev (15 locked crates, none known vulnerable).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 1.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `da779636698a` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_173456Z_desktop_da77963`
