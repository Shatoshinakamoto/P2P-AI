# 2026-11-30_074745Z_universal-container_2572afb — Universal sandbox container: setup, compose, pins and dependency scans

- **Date (UTC) / duration:** 2026-11-30T07:47:45Z / 10.1 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 2572afb4 / PR 637
- **Area / components under test:** universal-container (unit test)
- **Machine:** cloud container

## What was tested and why

setup.sh --universal (role tests), the universal node's resolver bound, options.json, setup bundle list, Dockerfile pins, compose hardening of compose.universal.yml, npm audit of deploy/universal-tools, govulncheck of gopls/gitleaks/osv-scanner builds.

## How it was run

a shell script running each check in turn (copied as command.txt)

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 10.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `2572afb4` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-30_074745Z_universal-container_2572afb`
