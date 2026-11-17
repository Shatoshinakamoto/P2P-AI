# 2026-11-17_042949Z_node-python_9465a2d — Python node test suite with project copies and snapshots

- **Date (UTC) / duration:** 2026-11-17T04:29:49Z / 157.6 s
- **Requested by / task or thread:** TandemForge interop phase 5b
- **Commit / branch / PR:** 9465a2dbbc7638b3ceeeeec963acae37c842fbdc / claude/project-thread-c44h2m
- **Area / components under test:** node-python (unit test)
- **Machine:** cloud container

## What was tested and why

The whole Python node suite after adding project copies (workspace_materialize/drop/prune, sync_v1 and prune_v1), snapshots for run_job and session_open (workspace_v1), and the opt-in config workspace_root plus workspace_max_bytes. New tests: tests/test_workspace.py (paths, manifest, totals, downloads, gateway statuses, total cap, lock, prune, snapshot, links, config) and two node tests in tests/test_sandbox.py.

## How it was run

pytest -q tests/ in P2P-AI-Nodes/Python with Python 3.13 in a scratch venv (pytest, pytest-asyncio).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 157.6 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `9465a2dbbc76` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_042949Z_node-python_9465a2d`
