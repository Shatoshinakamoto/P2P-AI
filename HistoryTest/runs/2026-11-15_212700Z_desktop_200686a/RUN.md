# 2026-11-15_212700Z_desktop_200686a — First look at the desktop window (dk4 build)

- **Date (UTC) / duration:** 2026-11-15T21:27:00Z / not recorded
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 200686a0 / #497
- **Area / components under test:** desktop (manual test)
- **Machine:** user PC (Windows)

## What was tested and why

Opened the dk4 release p2p-desktop.exe on the Windows PC with screen control, as Pheonix asked, before merging PR 497.

## How it was run

Started D:\p2p-ai-ci\dk4\target\release\p2p-desktop.exe and took a screenshot of its window.

Only a written report of this run is available here: the raw logs are not in this folder.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

The window showed Edge's 'can't reach this page: 127.0.0.1 refused to connect' instead of the app.

passed 0, failed 1, skipped not counted.

## Failures and analysis

dk4 built the shell with plain 'cargo build --release'. Without the tauri/custom-protocol feature Tauri stays in dev mode and loads devUrl (http://127.0.0.1:5173). Fixed in 1180e96a: 'npm run release' (tauri build --no-bundle) and a compile_error! that refuses dev-mode release builds. dk4's pass verdict covered build, clippy and tests, not using the window.

## Verdict: fail

No reason recorded.

## How to reproduce

Build with cargo build --release (before 1180e96a) and start the exe.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/dk4-window-loads-dev-server.jpg`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_212700Z_desktop_200686a`
