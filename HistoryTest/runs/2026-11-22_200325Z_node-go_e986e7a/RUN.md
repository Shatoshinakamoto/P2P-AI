# 2026-11-22_200325Z_node-go_e986e7a — Go node unit tests with one status read in flight per path (race)

- **Date (UTC) / duration:** 2026-11-22T20:03:25Z / 59.0 s
- **Requested by / task or thread:** thread:fix-gateway-heartbeat-timeout
- **Commit / branch / PR:** e986e7a03dff38d6fdfa7c64c731a49928dfe4d1 / claude/project-thread-s7n6l5
- **Area / components under test:** node-go (unit test)
- **Machine:** cloud container

## What was tested and why

Go node package incl. new tests: given-up reads do not pile up, a 429/503 status read uses the last reading

## How it was run

go test -race ./...

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 8, failed 1, skipped 5 (packages); exit code 1; duration 59.0 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 1.

## How to reproduce

Check out commit `e986e7a03dff` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-22_200325Z_node-go_e986e7a`
