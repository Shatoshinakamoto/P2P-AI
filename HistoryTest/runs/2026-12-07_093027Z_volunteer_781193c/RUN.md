# 2026-12-07_093027Z_volunteer_781193c — ADR-039 follow-up: volunteer setup suites (compose GATEWAY_ORCH_BLOCKS_FILE)

- **Date (UTC) / duration:** 2026-12-07T09:30:27Z / 19.1 s
- **Requested by / task or thread:** claude
- **Commit / branch / PR:** 781193c1c02b5f4e0fe5e5055ba6194690ce219f / claude/project-thread-b9erpn
- **Area / components under test:** volunteer (integration test)
- **Machine:** cloud container

## What was tested and why

setup.sh suites

## How it was run

test_volunteer_*.py

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 101, failed 3, skipped 0 (tests); exit code 1; duration 19.1 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 1.

## How to reproduce

see command.txt

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_093027Z_volunteer_781193c`
