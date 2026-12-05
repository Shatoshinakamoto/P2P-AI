# 2026-12-05_143516Z_licence_4b17855-2 — LIC-8 licence mirror + fingerprint sync-check tests

- **Date (UTC) / duration:** 2026-12-05T14:35:16Z / 0.4 s
- **Requested by / task or thread:** thread: Add license-aware routing and detection
- **Commit / branch / PR:** 4b17855204bcd603ec6cef0f58b73db236e17558 / not recorded
- **Area / components under test:** licence (unit test)
- **Machine:** cloud container

## What was tested and why

Sync-check regression tests incl. the new fingerprint drift case; real repo passes with nexus-engine present.

## How it was run

python3 -I scripts/test_licence_mirror_sync_check.py

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 0.4 s.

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

Check this folder: `python3 scripts/history_test.py verify 2026-12-05_143516Z_licence_4b17855-2`
