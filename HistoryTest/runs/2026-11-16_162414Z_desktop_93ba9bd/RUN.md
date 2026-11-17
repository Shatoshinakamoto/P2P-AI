# 2026-11-16_162414Z_desktop_93ba9bd — Desktop app R1 (React view): full PC build, checks and release exe

- **Date (UTC) / duration:** 2026-11-16T16:24:14Z / not recorded
- **Requested by / task or thread:** desktop redesign R1 thread
- **Commit / branch / PR:** 93ba9bd0 / 512
- **Area / components under test:** desktop (build test)
- **Machine:** user PC (Windows)

## What was tested and why

The React + TypeScript view of the desktop app (redesign phase R1) built from source on the Windows PC, to prove it builds and passes every check there, not only in the cloud.

## How it was run

Source tarball dk7-src-93ba9bd0.tar.gz (SHA-256 checked in the log) extracted to D:\p2p-ai-ci\dk7; dk7-build.cmd ran npm ci, npm run check, npm test, npm audit, cargo fmt --check, cargo clippy -D warnings, cargo test, then npm run release (tauri build --no-bundle) with the stable MSVC toolchain.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs\dk7.txt (collected 2026-11-16 ~16:35Z)` on 2026-11-16T21:42:16Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

npm ci ok; tsc check ok; view tests 10/10; npm audit 0 vulnerabilities; fmt ok; clippy ok with -D warnings; cargo test 4/4; release p2p-desktop.exe built (13,318,144 bytes). Every step exit 0.

passed 14, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

every step exited 0

## How to reproduce

Copy the tarball and dk7-build.cmd from the PR head to the PC and run dk7-build.cmd; it writes logs\dk7.txt.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/dk7.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-16_162414Z_desktop_93ba9bd`
