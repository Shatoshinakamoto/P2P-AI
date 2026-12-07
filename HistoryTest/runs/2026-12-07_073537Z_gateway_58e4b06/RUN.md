# 2026-12-07_073537Z_gateway_58e4b06 — Go gateway vet + tests, M9/M10 branch after main (667, 668) merged in

- **Date (UTC) / duration:** 2026-12-07T07:35:37Z / 154.1 s
- **Requested by / task or thread:** ADR-039 M9/M10 thread
- **Commit / branch / PR:** 58e4b06a75f2899368ae65e76620f4189be47b46 / claude/project-thread-bfm2wz
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

Whole Go gateway with the routing setup and inject relay, after merging main

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 8, failed 0, skipped 3 (packages); exit code 0; duration 154.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `58e4b06a75f2` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_073537Z_gateway_58e4b06`
