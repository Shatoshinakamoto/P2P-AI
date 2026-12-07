# 2026-12-07_100839Z_gateway_09125e2 — E9b+E9c gateway tests after merging main (696)

- **Date (UTC) / duration:** 2026-12-07T10:08:39Z / 155.9 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 09125e2eb8c4416eff1d017219ad849a804b7976 (plus uncommitted changes) / PR 697
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

Go gateway package tests on PR 697 merged with main 4b3e3aec

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 1, failed 0, skipped 0 (packages); exit code 0; duration 155.9 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `09125e2eb8c4` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_100839Z_gateway_09125e2`
