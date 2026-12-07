# 2026-12-07_093237Z_volunteer_01ab6ed — ADR-039 follow-up after main 0f7a1131 merged in: volunteer setup suites

- **Date (UTC) / duration:** 2026-12-07T09:32:37Z / 20.4 s
- **Requested by / task or thread:** claude
- **Commit / branch / PR:** 01ab6ed272c161bd07a81ad6280b1a8616787ac4 / claude/project-thread-b9erpn
- **Area / components under test:** volunteer (integration test)
- **Machine:** cloud container

## What was tested and why

setup.sh suites

## How it was run

test_volunteer_*.py

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 122, failed 0, skipped 0 (tests); exit code 0; duration 20.4 s.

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

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_093237Z_volunteer_01ab6ed`
