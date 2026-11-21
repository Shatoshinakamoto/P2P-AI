# 2026-11-21_172952Z_licence-notices_46e91a7 — third_party_notices: app stand-in packages skipped, unsafe keys still refused

- **Date (UTC) / duration:** 2026-11-21T17:29:52Z / 0.9 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 46e91a7f25c2981a285c2dd73cb98e01f3c70df6 (plus uncommitted changes) / claude/project-thread-8u4b8a
- **Area / components under test:** licence-notices (unit test)
- **Machine:** cloud container

## What was tested and why

New tests for npm_packages() plus the existing release_app tests, after letting the app's own file: folders count as project code.

## How it was run

pytest in the cloud container

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 0.9 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `46e91a7f25c2` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_172952Z_licence-notices_46e91a7`
