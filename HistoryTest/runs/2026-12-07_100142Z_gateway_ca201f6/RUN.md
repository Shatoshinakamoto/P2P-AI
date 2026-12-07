# 2026-12-07_100142Z_gateway_ca201f6 — E9c councils: Go gateway package tests

- **Date (UTC) / duration:** 2026-12-07T10:01:42Z / 137.8 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** ca201f6068a03e48424b92a7032e9b2b2a3daa71 (plus uncommitted changes) / claude/project-thread-hkmdqq (E9b+E9c)
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

Go gateway package tests with nexus_council.go + tests and the E9b native embed test (working tree on main cf1debdc)

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 1, failed 0, skipped 0 (packages); exit code 0; duration 137.8 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `ca201f6068a0` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_100142Z_gateway_ca201f6`
