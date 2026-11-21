# 2026-11-21_152203Z_node-python_9a1fd95 — Python node unit tests after the cold-read bound

- **Date (UTC) / duration:** 2026-11-21T15:22:03Z / 189.5 s
- **Requested by / task or thread:** thread:fix-gateway-heartbeat-timeout
- **Commit / branch / PR:** 9a1fd955dcfa51d395fbc7deb9c657984941a445 / claude/project-thread-s7n6l5
- **Area / components under test:** node-python (unit test)
- **Machine:** cloud container

## What was tested and why

Python node test suite including the new first-read test

## How it was run

python -m pytest -q

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 189.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `9a1fd955dcfa` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_152203Z_node-python_9a1fd95`
