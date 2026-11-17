# 2026-11-17_185041Z_node-python_7d1c3e0 — Windows PC: Python node tools_v1 + delta against the real Go gateway

- **Date (UTC) / duration:** 2026-11-17T18:50:41Z / not recorded
- **Requested by / task or thread:** tandemforge-client-thread
- **Commit / branch / PR:** 7d1c3e0 / not recorded (test harness at 47a46e9)
- **Area / components under test:** node-python (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

python_node_delta_e2e.py --tools on Windows 11: Go 1.27.3 gateway built from main, Python node, Node.js v24.21.0 toolkit (no network namespace on Windows).

## How it was run

Source of main 7d1c3e0 with scripts/shell_session_stack_e2e.py from 47a46e9 (child_env passes SystemRoot/SystemDrive and a private TEMP on Windows; the first attempt failed without it, kept in results). Python 3.12 venv, background, no window.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 19, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Check out commit `7d1c3e0` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/gateway.log`: log of the run
- `logs/node.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/e2e.txt`: result file
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_185041Z_node-python_7d1c3e0`
