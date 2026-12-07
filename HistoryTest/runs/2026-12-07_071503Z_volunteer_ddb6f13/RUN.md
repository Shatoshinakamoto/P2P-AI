# 2026-12-07_071503Z_volunteer_ddb6f13 — ADR-039 M5: volunteer setup suites (incl. --also-join auto-orch)

- **Date (UTC) / duration:** 2026-12-07T07:15:03Z / 20.5 s
- **Requested by / task or thread:** claude
- **Commit / branch / PR:** ddb6f1355d29f5cae5f491166d29cbaeb456e6f9 / claude/project-thread-b9erpn
- **Area / components under test:** volunteer (integration test)
- **Machine:** cloud container

## What was tested and why

deploy/volunteer setup.sh test suites

## How it was run

python3 -I scripts/test_volunteer_*.py

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 117, failed 0, skipped 0 (tests); exit code 0; duration 20.5 s.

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

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_071503Z_volunteer_ddb6f13`
