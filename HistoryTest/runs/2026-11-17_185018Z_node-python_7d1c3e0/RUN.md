# 2026-11-17_185018Z_node-python_7d1c3e0 — Windows PC: Python node tool tests (tools_v1)

- **Date (UTC) / duration:** 2026-11-17T18:50:18Z / not recorded
- **Requested by / task or thread:** tandemforge-client-thread
- **Commit / branch / PR:** 7d1c3e0 / not recorded
- **Area / components under test:** node-python (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

tests/test_toolhost.py on Windows 11 with Node.js v24.21.0 and Python 3.12 venv: pins, config, refusals and the real toolkit under Node's permission model, plus the node-level workspace_tool command.

## How it was run

Source of main 7d1c3e0 unpacked into D:\p2p-ai-ci\tfwin2; venv with cryptography 50.0.2 and pytest 9.2.0; pytest -q tests/test_toolhost.py -rs, run in the background without a window.

Only a written report of this run is available here: the raw logs are not in this folder.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 11, failed 0, skipped 6.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Check out commit `7d1c3e0` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/pytest.txt`: result file
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_185018Z_node-python_7d1c3e0`
