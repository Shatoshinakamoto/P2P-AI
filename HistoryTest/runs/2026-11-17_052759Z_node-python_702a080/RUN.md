# 2026-11-17_052759Z_node-python_702a080 — Python node suite with discover_clients

- **Date (UTC) / duration:** 2026-11-17T05:27:59Z / 157.0 s
- **Requested by / task or thread:** client-discovery-C2
- **Commit / branch / PR:** 702a080b3684d66b19124db560593335554434c0 (plus uncommitted changes) / claude/project-thread-c44h2m
- **Area / components under test:** node-python (unit test)
- **Machine:** cloud container

## What was tested and why

Whole Python node suite including test_discover_clients_lists_only_gateways_open_to_users.

## How it was run

pytest -q tests/ (Python 3.13 scratch venv).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 157.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `702a080b3684` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_052759Z_node-python_702a080`
