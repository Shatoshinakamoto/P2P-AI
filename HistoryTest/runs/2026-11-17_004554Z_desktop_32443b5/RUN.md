# 2026-11-17_004554Z_desktop_32443b5 — Desktop app R2 slice 3 (five new gateway pages): full PC build

- **Date (UTC) / duration:** 2026-11-17T00:45:54Z / not recorded
- **Requested by / task or thread:** desktop redesign R2 slice 3
- **Commit / branch / PR:** 32443b5b / 512
- **Area / components under test:** desktop (build test)
- **Machine:** user PC (Windows)

## What was tested and why

The R2 slice 3 code (insight.rs, six new Tauri commands, the five new pages, sticky sidebar) built on the Windows PC; first compile of gateway_explain, gateway_missions, gateway_experimental, gateway_federation, gateway_settings and check_settings in the Tauri shell.

## How it was run

Tarball dk10-src-32443b5b.tar.gz (SHA-256 in the log) to D:\p2p-ai-ci\dk10, started minimized in the background while Pheonix used the PC (allowed; no window opened); dk10-build.cmd: npm ci, check, test, audit; core fmt, clippy -D warnings, cargo test; shell fmt, clippy -D warnings, cargo test; npm run release.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs\dk10.txt (collected 2026-11-17 ~00:58Z)` on 2026-11-17T00:58:49Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Every step exit 0: view tests 15/15, npm audit 0, core and shell fmt and clippy -D warnings clean, 51 Rust tests pass (47 core plus 4 shell), release p2p-desktop.exe built (14,113,792 bytes).

passed 66, failed 0, skipped not counted.

## Failures and analysis

None. The real window check of the R2 pages waits until Pheonix is away from the PC.

## Verdict: pass

every step exited 0

## How to reproduce

Copy the tarball and dk10-build.cmd to D:\p2p-ai-ci and run dk10-build.cmd; it writes logs\dk10.txt.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/dk10.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_004554Z_desktop_32443b5`
