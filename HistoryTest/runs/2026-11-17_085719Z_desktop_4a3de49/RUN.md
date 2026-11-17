# 2026-11-17_085719Z_desktop_4a3de49 — Desktop app build and checks on the Windows PC at main 4a3de497 (dk21)

- **Date (UTC) / duration:** 2026-11-17T08:57:19Z / not recorded
- **Requested by / task or thread:** desktop thread, Pheonix's env visibility ask
- **Commit / branch / PR:** 4a3de497 / #554
- **Area / components under test:** desktop (build test)
- **Machine:** user PC (Windows)

## What was tested and why

Windows build of the desktop app at main after #554, with the app's own checks, for the live window check.

## How it was run

D:\p2p-ai-ci\dk21-build.cmd: npm ci, npm run check, npm test, npm audit (high), core clippy and tests, shell clippy and tests, npm run release; exit codes in the log. Volume label and serial lines removed.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Every step exited 0; p2p-desktop.exe built.

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Check out commit `4a3de497` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/dk21.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_085719Z_desktop_4a3de49`
