# 2026-11-11_091208Z_history-test_8a3a8e0 — Unit tests of the HistoryTest recorder

- **Date (UTC) / duration:** 2026-11-11T09:12:08Z / 0.2 s
- **Requested by / task or thread:** Design experimental autopilot and auto-improve
- **Commit / branch / PR:** 8a3a8e0766db49a12419e2e969079ca35933c626 / claude/project-thread-nnbpxn
- **Area / components under test:** history-test (unit test)
- **Machine:** cloud container

## What was tested and why

The recorder that writes this archive (scripts/history_test.py), tested before its first use: redaction of secrets and personal details, the copy rules (symlinks, hostile names, secret-looking files, model weights, size limits), checksum and chain checks, index generation with the CSV formula guard, notes and the invalid mark, and the wrapped command.

## How it was run

Python unittest, run in isolated mode (-I) from the repository root. No network, no Docker.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 17, failed 0, skipped 0 (tests); exit code 0; duration 0.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

python3 -I scripts/test_history_test.py

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_091208Z_history-test_8a3a8e0`
