# 2026-12-07_082358Z_node-go_6cf0685 — ADR-038 E5: Go node shard, splitlocal and cmd tests

- **Date (UTC) / duration:** 2026-12-07T08:23:58Z / 51.9 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 6cf06858905696079e7012bd98c9c00e102d5d44 / not recorded
- **Area / components under test:** node-go (unit test)
- **Machine:** cloud container

## What was tested and why

p2pshard engine config/--engine/argv/registration and p2psplit engine choice, CA without URI constraint, NEXUS tail command, run.json; plus the rest of the Go node module

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 12, failed 0, skipped 8 (packages); exit code 0; duration 51.9 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `6cf068589056` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_082358Z_node-go_6cf0685`
