# 2026-11-17_004444Z_desktop_32443b5 — Desktop core tests and clippy with the insight module (R2 slice 3)

- **Date (UTC) / duration:** 2026-11-17T00:44:44Z / 1.1 s
- **Requested by / task or thread:** desktop redesign R2 slice 3
- **Commit / branch / PR:** 32443b5b84651172283f8d5bd3aadb6e3d537243 / 512
- **Area / components under test:** desktop (unit test)
- **Machine:** cloud container

## What was tested and why

The new read-only views of insight.rs (scheduler explain, missions, experimental, federation, settings schema and settings check): parsing, bounding, allow-lists for model names, trust levels and setting names, refusal of secret settings, feature-off mapping. Plus every older core test, rustfmt and clippy -D warnings.

## How it was run

cargo fmt --check, cargo test and cargo clippy --all-targets -D warnings in P2P-AI-Desktop/core on the cloud container (Linux).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 1.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cd P2P-AI-Desktop/core && cargo fmt --check && cargo test && cargo clippy --all-targets -- -D warnings

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_004444Z_desktop_32443b5`
