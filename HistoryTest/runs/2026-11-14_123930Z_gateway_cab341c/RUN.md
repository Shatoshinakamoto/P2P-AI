# 2026-11-14_123930Z_gateway_cab341c — S1b hint line: deliberate faults must fail the tests

- **Date (UTC) / duration:** 2026-11-14T12:39:30Z / 4.0 s
- **Requested by / task or thread:** Design idle-time network self-training
- **Commit / branch / PR:** cab341c337fbc1af7fe3bb9320741d97ffa67db0 / claude/project-thread-wray30
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

Proves the new hint tests guard the five security rules of experience_hints.go: the off switch, origin trust, evidence threshold, tool allow-list and own-records-only.

## How it was run

hint_faults.sh (attached): one sed fault at a time in experience_hints.go, go test -run ExperienceHints, file restored after each.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 5, failed 0, skipped not counted; exit code 0; duration 4.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `cab341c337fb` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/hint_faults.sh`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-14_123930Z_gateway_cab341c`
