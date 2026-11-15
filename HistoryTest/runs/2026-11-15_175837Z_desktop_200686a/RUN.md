# 2026-11-15_175837Z_desktop_200686a — Desktop app Windows build: every check passes (dk4)

- **Date (UTC) / duration:** 2026-11-15T17:58:37Z / 200.0 s
- **Requested by / task or thread:** restructure thread
- **Commit / branch / PR:** 200686a0 / desktop-core
- **Area / components under test:** desktop (build test)
- **Machine:** user PC (Windows)

## What was tested and why

The desktop app on the Windows PC after the lint fix: view, Tauri shell and core.

## How it was run

dk4-build.cmd (as dk3) from dk4-src-200686a0.tar.gz, SHA-256 checked: npm ci, check, test, build; cargo +stable-x86_64-pc-windows-msvc fmt --check, clippy --all-targets -D warnings, test, build --release in src-tauri; cargo test in core.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

npm ci 0, type check 0, view tests 0 (6 of 6), view build 0; cargo fmt 0, clippy 0 (no warnings), shell tests 2 of 2, release build 0 (p2p-desktop.exe, 10,751,488 bytes); core 13 of 13. The window was not opened in this run (no one at the PC to look at it).

passed 9, failed 0, skipped not counted; duration 200.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Copy dk4-src-200686a0.tar.gz and dk4-build.cmd to D:\p2p-ai-ci and run dk4-build.cmd.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/dk4-build.cmd`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/dk4.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_175837Z_desktop_200686a`
