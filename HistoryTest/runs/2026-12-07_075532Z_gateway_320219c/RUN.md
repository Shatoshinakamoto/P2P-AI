# 2026-12-07_075532Z_gateway_320219c — Go gateway vet + tests, PR 675 after main (671-674) merged in

- **Date (UTC) / duration:** 2026-12-07T07:55:32Z / 158.0 s
- **Requested by / task or thread:** ADR-039 M9/M10 thread
- **Commit / branch / PR:** 320219cc597f76c7e3d87f0e8da5218ffa770f6c / PR-675
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

Whole Go gateway with the routing setup and inject relay, after merging main with PRs 671-674

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 8, failed 0, skipped 3 (packages); exit code 0; duration 158.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `320219cc597f` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_075532Z_gateway_320219c`
