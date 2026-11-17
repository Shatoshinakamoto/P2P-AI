# 2026-11-17_091310Z_node-python_5bb4573 — Python node suite with workspace tools (tools_v1)

- **Date (UTC) / duration:** 2026-11-17T09:13:10Z / 177.9 s
- **Requested by / task or thread:** tandemforge-client-thread
- **Commit / branch / PR:** 5bb4573f9cfe74db0281fcd981c2de1deb3e264c / claude/project-thread-c44h2m
- **Area / components under test:** node-python (unit test)
- **Machine:** cloud container

## What was tested and why

The whole Python node suite after porting the Go node's toolkit host (toolhost.py, toolkit.py, tests/test_toolhost.py), with Node.js 22.23.4 present so the real-toolkit tests run.

## How it was run

pytest in P2P-AI-Nodes/Python with the session venv (Python 3.13, node requirements).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 177.9 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `5bb4573f9cfe` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_091310Z_node-python_5bb4573`
