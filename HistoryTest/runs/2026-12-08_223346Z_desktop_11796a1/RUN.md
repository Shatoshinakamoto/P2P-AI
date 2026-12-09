# 2026-12-08_223346Z_desktop_11796a1 — Desktop cargo test (app/src-tauri) at PR 718 head, Linux

- **Date (UTC) / duration:** 2026-12-08T22:33:46Z / 0.5 s
- **Requested by / task or thread:** claude
- **Commit / branch / PR:** 11796a19a305412c5fd7781ed58d7a89f1fe2740 / PR 718
- **Area / components under test:** desktop (unit test)
- **Machine:** cloud container

## What was tested and why

PC local-ci/desktop failed at step 8 (src-tauri cargo test, exit 101) on 11796a19 after setup-bundle.list refresh; check on Linux whether the change breaks it

## How it was run

cargo test in P2P-AI-Desktop/app/src-tauri

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 0.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cd P2P-AI-Desktop/app/src-tauri && cargo test

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-08_223346Z_desktop_11796a1`
