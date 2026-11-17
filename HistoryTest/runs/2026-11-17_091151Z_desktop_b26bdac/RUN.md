# 2026-11-17_091151Z_desktop_b26bdac — Connectivity page after merging main's Security page: core, shell, UI tests and smoke

- **Date (UTC) / duration:** 2026-11-17T09:11:51Z / 5.6 s
- **Requested by / task or thread:** NAT traversal thread, phase 5
- **Commit / branch / PR:** b26bdac668634f7dde8eeb8c8b6ad00c1a33be48 / 567
- **Area / components under test:** desktop (unit test)
- **Machine:** cloud container

## What was tested and why

Re-check of PR 567 after merging main (the Security page, PR 568) into it: both pages, the shared view list, main.rs commands and the UI smoke mocks.

## How it was run

cargo fmt/clippy/test in core and the Tauri shell, tsc, node tests, vite build, Playwright UI smoke with mocked IPC.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 1; duration 5.6 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 1.

## How to reproduce

Check out commit `b26bdac66863` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_091151Z_desktop_b26bdac`
