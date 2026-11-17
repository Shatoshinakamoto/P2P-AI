# 2026-11-17_091208Z_desktop_25e6672 — Connectivity page after merging main's Security page: core, shell, UI tests and smoke (rerun)

- **Date (UTC) / duration:** 2026-11-17T09:12:08Z / 3.8 s
- **Requested by / task or thread:** NAT traversal thread, phase 5
- **Commit / branch / PR:** 25e667223428a28c921c5c81f9d73f66de7948fd / 567
- **Area / components under test:** desktop (unit test)
- **Machine:** cloud container

## What was tested and why

Re-check of PR 567 after merging main (the Security page, PR 568), after cargo fmt.

## How it was run

cargo fmt/clippy/test in core and the Tauri shell, tsc, node tests, vite build, Playwright UI smoke with mocked IPC.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 101; duration 3.8 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 101.

## How to reproduce

Check out commit `25e667223428` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_091208Z_desktop_25e6672`
