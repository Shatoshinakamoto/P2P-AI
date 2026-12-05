# 2026-12-05_143515Z_licence_4b17855 — LIC-8 desktop: node --test incl. licence-detect

- **Date (UTC) / duration:** 2026-12-05T14:35:15Z / 0.2 s
- **Requested by / task or thread:** thread: Add license-aware routing and detection
- **Commit / branch / PR:** 4b17855204bcd603ec6cef0f58b73db236e17558 / not recorded
- **Area / components under test:** licence (unit test)
- **Machine:** cloud container

## What was tested and why

Desktop model/view tests plus the new licence-detect tests.

## How it was run

node --test (Node 22 type stripping)

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 32, failed 0, skipped 0 (packages); exit code 0; duration 0.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `4b17855204bc` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-05_143515Z_licence_4b17855`
