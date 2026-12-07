# 2026-12-07_093557Z_desktop_01ab6ed — ADR-039 follow-up after main 0f7a1131 merged in: desktop core, app, Tauri

- **Date (UTC) / duration:** 2026-12-07T09:35:57Z / 20.2 s
- **Requested by / task or thread:** claude
- **Commit / branch / PR:** 01ab6ed272c161bd07a81ad6280b1a8616787ac4 / claude/project-thread-b9erpn
- **Area / components under test:** desktop (unit test)
- **Machine:** cloud container

## What was tested and why

desktop fmt/clippy/tests

## How it was run

see command.txt

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 46, failed 0, skipped 0 (packages); exit code 0; duration 20.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

see command.txt

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_093557Z_desktop_01ab6ed`
