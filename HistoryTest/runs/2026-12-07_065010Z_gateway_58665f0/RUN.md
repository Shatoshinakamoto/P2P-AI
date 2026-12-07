# 2026-12-07_065010Z_gateway_58665f0 — Go gateway vet + tests after Windows test fixes

- **Date (UTC) / duration:** 2026-12-07T06:50:10Z / 150.1 s
- **Requested by / task or thread:** claude
- **Commit / branch / PR:** 58665f09b4705bae47aaa60f69c9529941c3a067 / PR 665
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

whole Go gateway, incl. engine_shadow_test.go and fabric_boards_test.go; GOOS=windows vet

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 8, failed 0, skipped 3 (packages); exit code 0; duration 150.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `58665f09b470` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_065010Z_gateway_58665f0`
