# 2026-11-17_075702Z_desktop_b34c26b — Desktop app release build on the Windows PC (dk20)

- **Date (UTC) / duration:** 2026-11-17T07:57:02Z / not recorded
- **Requested by / task or thread:** desktop admin port thread, step 4 PC check
- **Commit / branch / PR:** b34c26b1 / #542
- **Area / components under test:** desktop (build test)
- **Machine:** user PC (Windows)

## What was tested and why

Release build of the desktop app at the #542 merge commit on the Windows PC, for the Missions and Experimental window check.

## How it was run

D:\p2p-ai-ci\dk20-build.cmd: unpack the source tarball, npm ci, vite build, cargo build --release of the Tauri shell; every step's exit code is in the log. Volume label and serial lines removed.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Every step exited 0; p2p-desktop.exe built (14.9 MB).

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Check out commit `b34c26b1` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/dk20.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_075702Z_desktop_b34c26b`
