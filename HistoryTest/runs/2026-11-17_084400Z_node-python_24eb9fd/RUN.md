# 2026-11-17_084400Z_node-python_24eb9fd — Python node full suite with delta_v1 and the flat workspace results

- **Date (UTC) / duration:** 2026-11-17T08:44:00Z / 158.0 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 24eb9fd5 / claude/project-thread-c44h2m
- **Area / components under test:** node-python (unit test)
- **Machine:** cloud container

## What was tested and why

All Python node tests, including 9 new delta tests and the node-level delta through the mock gateway.

## How it was run

pytest -q in P2P-AI-Nodes/Python

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 158.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `24eb9fd5` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_084400Z_node-python_24eb9fd`
