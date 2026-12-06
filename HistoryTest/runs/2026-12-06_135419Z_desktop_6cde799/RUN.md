# 2026-12-06_135419Z_desktop_6cde799 — setup-bundle.list is current after the native sandbox files

- **Date (UTC) / duration:** 2026-12-06T13:54:19Z / 0.1 s
- **Requested by / task or thread:** native sandbox build thread (NB1-NB4)
- **Commit / branch / PR:** 6cde79941a2708e1fc04519a8b18a7ec53275461 / 663
- **Area / components under test:** desktop (build test)
- **Machine:** cloud container

## What was tested and why

The desktop local-ci step scripts/setup_bundle.py check, run before the PC gets to PR 663; it was stale (5 new Go files) and was refreshed in 6cde7994.

## How it was run

python3 -I scripts/setup_bundle.py check

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 0.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

python3 -I scripts/setup_bundle.py check

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-06_135419Z_desktop_6cde799`
