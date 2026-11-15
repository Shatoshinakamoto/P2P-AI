# 2026-11-15_174441Z_desktop_210c71f — Desktop app first Windows build (dk2)

- **Date (UTC) / duration:** 2026-11-15T17:44:41Z / 300.0 s
- **Requested by / task or thread:** restructure thread
- **Commit / branch / PR:** 210c71fc / desktop-core
- **Area / components under test:** desktop (build test)
- **Machine:** user PC (Windows)

## What was tested and why

First build of the desktop app on the Windows PC (Rust 1.99.1, Node 24.21, Visual Studio 2026, WebView2 157): view checks, Tauri shell lint, tests and release build, core tests.

## How it was run

dk2-build.cmd in D:\p2p-ai-ci\dk2 from dk2-src-210c71fc.tar.gz (SHA-256 checked): npm ci, npm run check, npm test, npm run build; cargo fmt, clippy, test, build --release in src-tauri with the default GNU toolchain; cargo test in core. dk1-prep.txt is the read-only tool check before it.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

View: npm ci, type check, 6 tests and build passed. Core: 13 of 13 tests passed on Windows. Tauri shell: clippy, test and build all stopped in tauri-build: src-tauri/icons/icon.ico not found (needed for the Windows resource). The log's exit codes show 0 for failed steps because cmd expanded %ERRORLEVEL% when the block was read (fixed in dk3 with delayed expansion).

passed 2, failed 1, skipped not counted; duration 300.0 s.

## Failures and analysis

Missing icons/icon.ico. Fixed by tools/make_icon.py, which draws placeholder icons, and bundle.icon in tauri.conf.json.

## Verdict: fail

No reason recorded.

## How to reproduce

Copy dk2-src-210c71fc.tar.gz and dk2-build.cmd to D:\p2p-ai-ci and run dk2-build.cmd.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/dk2-build.cmd`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/dk1-prep.txt`: log of the run
- `logs/dk2.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_174441Z_desktop_210c71f`
