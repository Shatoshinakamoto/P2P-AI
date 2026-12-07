# 2026-12-07_121550Z_volunteer_d5de86c — M6 option B: volunteer compose env

- **Date (UTC) / duration:** 2026-12-07T12:15:50Z / 26.5 s
- **Requested by / task or thread:** claude
- **Commit / branch / PR:** d5de86ce450d3d357dff1749bb228facfa049e8b / claude/project-thread-b9erpn
- **Area / components under test:** volunteer (unit test)
- **Machine:** cloud container

## What was tested and why

All volunteer setup suites + API docs after GATEWAY_ORCH_SWARM_COUNT in compose

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 135, failed 0, skipped 6 (tests); exit code 1; duration 26.5 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 1.

## How to reproduce

Check out commit `d5de86ce450d` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_121550Z_volunteer_d5de86c`
