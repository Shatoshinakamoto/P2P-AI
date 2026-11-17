# 2026-11-17_141039Z_node-go_75bd1b3 — Go node unit tests with bounded Ollama status reads

- **Date (UTC) / duration:** 2026-11-17T14:10:39Z / 38.6 s
- **Requested by / task or thread:** thread:fix-gateway-heartbeat-timeout
- **Commit / branch / PR:** 75bd1b3fd9c8413feebf7a42e1986231c8ec43b3 / claude/project-thread-s7n6l5
- **Area / components under test:** node-go (unit test)
- **Machine:** cloud container

## What was tested and why

Whole Go node test suite, including ollama_status_test.go (slow /api/tags and /api/ps answered from the last good reading within the timeout, stale answers expire, no cache means the timeout is returned, no second wait right after a timeout).

## How it was run

go test ./... -count=1 with Go 1.27.4.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 9, failed 0, skipped 5 (packages); exit code 0; duration 38.6 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `75bd1b3fd9c8` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_141039Z_node-go_75bd1b3`
