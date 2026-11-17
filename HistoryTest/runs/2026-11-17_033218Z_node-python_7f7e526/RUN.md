# 2026-11-17_033218Z_node-python_7f7e526 — Python node suite with session forwarding

- **Date (UTC) / duration:** 2026-11-17T03:32:18Z / 155.3 s
- **Requested by / task or thread:** TandemForge interop thread: phase 5a process sessions
- **Commit / branch / PR:** 7f7e5267968a5d88cb24d848cce6233d62533117 / claude/project-thread-c44h2m
- **Area / components under test:** node-python (unit test)
- **Machine:** cloud container

## What was tested and why

Full P2P-AI Python node test suite after adding session_open/session_op forwarding (sessions_v1) and the extra runner error codes. Includes 4 new session tests in tests/test_sandbox.py against a fake runner on a Unix socket.

## How it was run

Linux cloud container, Python 3.13 venv, run from P2P-AI-Nodes/Python.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 155.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `7f7e5267968a` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_033218Z_node-python_7f7e526`
