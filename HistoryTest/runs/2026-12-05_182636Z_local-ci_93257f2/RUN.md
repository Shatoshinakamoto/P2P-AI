# 2026-12-05_182636Z_local-ci_93257f2 — PC local-ci desktop on PR 656 head 93257f2c

- **Date (UTC) / duration:** 2026-12-05T18:26:36Z / 0.0 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 93257f2c / PR 656
- **Area / components under test:** local-ci (build test)
- **Machine:** user PC (Windows)

## What was tested and why

desktop check after fmt fix

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

fmt passed; clippy failed to compile main.rs ollama_install (E0308, code from main a5761381)

passed not counted, failed not counted, skipped not counted; exit code 0; duration 0.0 s.

## Failures and analysis

E0308 at src-tauri/src/main.rs:853

## Verdict: fail

The command ended with exit code 0.

## How to reproduce

Check out commit `93257f2c` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `logs/pc-desktop-93257f2.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-05_182636Z_local-ci_93257f2`
