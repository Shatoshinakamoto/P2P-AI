# 2026-11-15_181039Z_node-go_72b8a6d — Go node suite with the backend breaker

- **Date (UTC) / duration:** 2026-11-15T18:10:39Z / 32.2 s
- **Requested by / task or thread:** Backend-crash stall fix (enterprise-release thread)
- **Commit / branch / PR:** 72b8a6d65924438e21e3157ea6721bb8e05130a1 / local/node-job-limits
- **Area / components under test:** node-go (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

All Go node packages after the backend circuit breaker (backend_breaker_test.go added).

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 7, failed 0, skipped 3 (packages); exit code 0; duration 32.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `72b8a6d65924` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_181039Z_node-go_72b8a6d`
