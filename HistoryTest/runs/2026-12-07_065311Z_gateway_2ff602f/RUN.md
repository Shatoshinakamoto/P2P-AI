# 2026-12-07_065311Z_gateway_2ff602f — Go gateway vet + tests on 665 merged with main

- **Date (UTC) / duration:** 2026-12-07T06:53:11Z / 162.0 s
- **Requested by / task or thread:** claude
- **Commit / branch / PR:** 2ff602fc8e2d21adae6e5bebc7c34be08b56b4b8 / PR-665
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

whole Go gateway

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 8, failed 0, skipped 3 (packages); exit code 0; duration 162.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `2ff602fc8e2d` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_065311Z_gateway_2ff602f`
