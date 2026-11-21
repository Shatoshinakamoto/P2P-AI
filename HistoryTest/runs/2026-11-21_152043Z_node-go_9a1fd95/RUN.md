# 2026-11-21_152043Z_node-go_9a1fd95 — Go node unit tests after the cold-read bound

- **Date (UTC) / duration:** 2026-11-21T15:20:43Z / 78.6 s
- **Requested by / task or thread:** thread:fix-gateway-heartbeat-timeout
- **Commit / branch / PR:** 9a1fd955dcfa51d395fbc7deb9c657984941a445 / claude/project-thread-s7n6l5
- **Area / components under test:** node-go (unit test)
- **Machine:** cloud container

## What was tested and why

Go node package tests including the new first-read test

## How it was run

go test -race ./...

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 9, failed 0, skipped 5 (packages); exit code 0; duration 78.6 s.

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

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_152043Z_node-go_9a1fd95`
