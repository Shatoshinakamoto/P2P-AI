# 2026-12-07_070026Z_gateway_e5c0f28 — Go gateway vet + tests on 665 after NR-15 merged in

- **Date (UTC) / duration:** 2026-12-07T07:00:26Z / 158.4 s
- **Requested by / task or thread:** claude
- **Commit / branch / PR:** e5c0f28b6eff72cdae8ee192ccf363900d4b1ea3 / PR-665
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

whole Go gateway

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 8, failed 0, skipped 3 (packages); exit code 0; duration 158.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `e5c0f28b6eff` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_070026Z_gateway_e5c0f28`
