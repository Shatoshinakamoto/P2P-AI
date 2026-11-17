# 2026-11-17_065831Z_tandemforge_cb5d6b7 — Bandit on the C4c real-stack script

- **Date (UTC) / duration:** 2026-11-17T06:58:31Z / 0.2 s
- **Requested by / task or thread:** client-discovery-C4c
- **Commit / branch / PR:** cb5d6b7f / claude/project-thread-c44h2m
- **Area / components under test:** tandemforge (scan test)
- **Machine:** cloud container

## What was tested and why

Bandit -ll on scripts/tandemforge_gateway_mission_e2e.py.

## How it was run

bandit -ll on the file.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 1; duration 0.2 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 1.

## How to reproduce

Check out commit `cb5d6b7f` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_065831Z_tandemforge_cb5d6b7`
