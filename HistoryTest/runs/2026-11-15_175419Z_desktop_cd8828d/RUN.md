# 2026-11-15_175419Z_desktop_cd8828d — Desktop app Windows build with icons, MSVC toolchain (dk3)

- **Date (UTC) / duration:** 2026-11-15T17:54:19Z / 240.0 s
- **Requested by / task or thread:** restructure thread
- **Commit / branch / PR:** cd8828d5 / desktop-core
- **Area / components under test:** desktop (build test)
- **Machine:** user PC (Windows)

## What was tested and why

Second Windows build after adding the icons, with the MSVC toolchain (stable-x86_64-pc-windows-msvc, already installed) and correct exit codes.

## How it was run

dk3-build.cmd (dk2 plus setlocal EnableDelayedExpansion, cargo +stable-x86_64-pc-windows-msvc) from dk3-src-cd8828d5.tar.gz.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

View: all steps exit 0. Tauri shell: fmt 0; cargo test 2 of 2; cargo build --release 0, p2p-desktop.exe 10,751,488 bytes. Core: 13 of 13. clippy -D warnings failed (exit 101) on one doc comment: a list without a blank line before it (src/main.rs:17).

passed 6, failed 1, skipped not counted; duration 240.0 s.

## Failures and analysis

clippy doc_lazy_continuation-style finding on the file header; fixed in 200686a0 (blank lines around the list).

## Verdict: partial

No reason recorded.

## How to reproduce

Copy dk3-src-cd8828d5.tar.gz and dk3-build.cmd to D:\p2p-ai-ci and run dk3-build.cmd.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/dk3-build.cmd`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/dk3.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_175419Z_desktop_cd8828d`
