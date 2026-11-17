# 2026-11-17_002838Z_desktop_b6434c1 — Desktop app R2 (all slices so far, main merged): full PC build

- **Date (UTC) / duration:** 2026-11-17T00:28:38Z / not recorded
- **Requested by / task or thread:** desktop redesign R2 thread
- **Commit / branch / PR:** b6434c1f / 512
- **Area / components under test:** desktop (build test)
- **Machine:** user PC (Windows)

## What was tested and why

Everything on PR 512 after main was merged: the R2 pages, Toolkit calls and Model catalog, Edit limits (update_key, PATCH) and main's join file changes, built on the Windows PC. First compile of the gateway_tools, gateway_models and update_key commands.

## How it was run

Tarball dk9-src-b6434c1f.tar.gz (SHA-256 in the log) to D:\p2p-ai-ci\dk9, started minimized in the background; dk9-build.cmd: npm ci, check, test, audit; core fmt, clippy -D warnings, cargo test; shell fmt, clippy -D warnings, cargo test; npm run release.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs\dk9.txt (collected 2026-11-17 ~00:35Z)` on 2026-11-17T00:34:21Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Every step exit 0: view tests 15/15, npm audit 0, core and shell fmt and clippy clean, 43 Rust tests pass (core plus 4 shell), release p2p-desktop.exe built (13,740,544 bytes).

passed 58, failed 0, skipped not counted.

## Failures and analysis

None. The real window check waits until Pheonix is away from the PC.

## Verdict: pass

every step exited 0

## How to reproduce

Copy the tarball and dk9-build.cmd to D:\p2p-ai-ci and run dk9-build.cmd; it writes logs\dk9.txt.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/dk9.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_002838Z_desktop_b6434c1`
