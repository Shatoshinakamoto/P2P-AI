# 2026-11-17_084638Z_node-python_24eb9fd — Bandit and Semgrep on the Python node delta change and its e2e script

- **Date (UTC) / duration:** 2026-11-17T08:46:38Z / 4.0 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 24eb9fd5 / claude/project-thread-c44h2m
- **Area / components under test:** node-python (scan test)
- **Machine:** cloud container

## What was tested and why

SAST on workspace.py, node.py, httpx.py and scripts/python_node_delta_e2e.py.

## How it was run

bandit -q; semgrep p/python

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 4.0 s.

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

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_084638Z_node-python_24eb9fd`
