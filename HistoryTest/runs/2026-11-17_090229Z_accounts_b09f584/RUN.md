# 2026-11-17_090229Z_accounts_b09f584 — govulncheck of the account service with the container's Go 1.26.0 (expected findings)

- **Date (UTC) / duration:** 2026-11-17T09:02:29Z / 3.2 s
- **Requested by / task or thread:** Plan universal accounts across gateways
- **Commit / branch / PR:** b09f5844ede2c1ce41193ce565ee956ca7d3be6a / claude/project-thread-xj1lbo
- **Area / components under test:** accounts (scan test)
- **Machine:** cloud container

## What was tested and why

Shows that building with an unpatched Go 1.26.0 leaves standard library vulnerabilities reachable; images build with Go 1.27.4, which is clean.

## How it was run

GOTOOLCHAIN=go1.26.0 govulncheck v1.9.0 (DB 2026-11-11).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 3; duration 3.2 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 3.

## How to reproduce

Check out commit `b09f5844ede2` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_090229Z_accounts_b09f584`
