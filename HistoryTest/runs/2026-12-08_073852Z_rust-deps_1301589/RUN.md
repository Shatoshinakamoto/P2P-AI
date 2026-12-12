# 2026-12-08_073852Z_rust-deps_1301589 — serde_json 1.0.157 (RUSTSEC-2026-0649/0650) in five Rust projects

- **Date (UTC) / duration:** 2026-12-08T07:38:52Z / 24.3 s
- **Requested by / task or thread:** thread: Restructure P2P-AI network for NEXUS nodes
- **Commit / branch / PR:** 1301589470f19c531c4aa068bf31fde33be1b7e2 (plus uncommitted changes) / not recorded
- **Area / components under test:** rust-deps (unit test)
- **Machine:** cloud container

## What was tested and why

cargo test --locked for Desktop/core, Nodes/Rust, Nodes/nativebox; cargo check --locked for Desktop/app/src-tauri and Nodes/winbox-codex after cargo update -p serde_json --precise 1.0.157

## How it was run

/tmp script: cargo test/check --locked per project

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 24.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

for d in P2P-AI-Desktop/core P2P-AI-Nodes/Rust P2P-AI-Nodes/nativebox; do (cd $d && cargo test --locked); done; (cd P2P-AI-Nodes/winbox-codex && cargo check --locked); (cd P2P-AI-Desktop/app/src-tauri && cargo check --locked)

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-08_073852Z_rust-deps_1301589`
