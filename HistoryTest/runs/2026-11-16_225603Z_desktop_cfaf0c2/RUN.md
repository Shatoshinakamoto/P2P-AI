# 2026-11-16_225603Z_desktop_cfaf0c2 — Desktop app R2: full PC build, checks and release exe

- **Date (UTC) / duration:** 2026-11-16T22:56:03Z / not recorded
- **Requested by / task or thread:** desktop redesign R2 thread
- **Commit / branch / PR:** cfaf0c21 / 512
- **Area / components under test:** desktop (build test)
- **Machine:** user PC (Windows)

## What was tested and why

The R2 code (new core module observe.rs, five new Tauri commands, streaming compose, new pages) built from source on the Windows PC; the cloud cannot compile the Tauri shell, so this is the first compile of the new commands.

## How it was run

Tarball dk8-src-cfaf0c21.tar.gz (SHA-256 in the log) to D:\p2p-ai-ci\dk8; dk8-build.cmd: npm ci, check, test, audit; core cargo fmt --check, clippy -D warnings, cargo test; shell cargo fmt --check, clippy --all-targets -D warnings, cargo test; npm run release (tauri build --no-bundle), stable MSVC toolchain.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs\dk8.txt (collected 2026-11-16 ~23:05Z)` on 2026-11-16T23:03:55Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Every step exit 0: view tests 15/15, npm audit 0, core fmt and clippy clean, core tests 33/33, shell fmt and clippy clean (the five new commands compile without warnings), shell tests 4/4, release p2p-desktop.exe built (13,577,216 bytes).

passed 54, failed 0, skipped not counted.

## Failures and analysis

None. The real window check was not done in this run: Pheonix was in a game on the PC, and screen control would have hidden that window, so it waits.

## Verdict: pass

every step exited 0

## How to reproduce

Copy the tarball and dk8-build.cmd to D:\p2p-ai-ci and run dk8-build.cmd; it writes logs\dk8.txt.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/dk8.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-16_225603Z_desktop_cfaf0c2`
