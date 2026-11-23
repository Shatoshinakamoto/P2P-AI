# 2026-11-23_103817Z_desktop-bundle-pc_0d57332 — PC: Tauri shell checks and Windows release build with the embedded setup files

- **Date (UTC) / duration:** 2026-11-23T10:38:17Z / not recorded
- **Requested by / task or thread:** Bundle compose files into the volunteer app
- **Commit / branch / PR:** 0d57332b / 632
- **Area / components under test:** desktop-bundle-pc (build test)
- **Machine:** user PC (Windows)

## What was tested and why

The app half of the 0d57332 PC run, after adding NOTICE to the test copy: the Tauri shell (with rfd 0.15 and the new commands) and the Windows release build that carries the 782 setup files.

## How it was run

bs3-run.cmd hidden, same source folder and target as bs2: cargo fmt --check, cargo clippy --all-targets -D warnings, cargo test in src-tauri, npm run release.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs\bs3-app.txt` on 2026-11-23T10:46:01Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

fmt 0, clippy 0 (no warnings), tauri tests 4 passed, release exit 0: p2p-desktop.exe built, 25,069,056 bytes. Together with the 0d57332 core and live results all PC checks of this change pass.

passed 4, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Check out commit `0d57332b` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/bs3/bs3-app.txt`: log of the run
- `logs/bs3/bs3-run.cmd`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_103817Z_desktop-bundle-pc_0d57332`
