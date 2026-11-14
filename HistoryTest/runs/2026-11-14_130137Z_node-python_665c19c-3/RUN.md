# 2026-11-14_130137Z_node-python_665c19c-3 — test_manager_control.py repeated 5 times on Windows

- **Date (UTC) / duration:** 2026-11-14T13:01:37Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** 665c19c / PR #472
- **Area / components under test:** node-python (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

test_manager_control.py repeated 5 times on Windows

## How it was run

Fresh bundle clone (autocrlf=true) of 665c19cf on the Windows PC, Python 3.12.0, no Docker. Command: python -m pytest -q tests/test_manager_control.py, 5 runs

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `/mnt/project-files/history-in/toolkits/rd45-665c19c` on 2026-11-14T13:01:37Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Runs 1-4: 53 passed, 3 skipped. Run 5: 1 failed (same test, same WinError 10053), 52 passed.

passed 4, failed 1, skipped not counted.

## Failures and analysis

Intermittent, about 1 in 6 runs across both: the client gets WinError 10053 (connection aborted) on the POST that the manager refuses with 403 (no Origin). Likely the server answers and closes before reading the request body, which Windows turns into a connection abort for the client. Not related to the MacosDefaults fix; it also ran while the CPU was busy with Autopilot evals.

## Verdict: partial

Intermittent Windows socket abort, test or manager fault to be decided by the owner.

## How to reproduce

Clone 665c19cf on Windows and run: python -m pytest -q tests/test_manager_control.py, 5 runs

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/rd45-665c19c/about.txt`: log of the run
- `logs/rd45-665c19c/rd45-clone.log`: log of the run
- `logs/rd45-665c19c/rd45-env.log`: log of the run
- `logs/rd45-665c19c/rd45-packaging.log`: log of the run
- `logs/rd45-665c19c/rd45-pip.log`: log of the run
- `logs/rd45-665c19c/rd45-python.log`: log of the run
- `logs/rd45-665c19c/rd45-sha.txt`: log of the run
- `logs/rd45-665c19c/rd45b-run1.log`: log of the run
- `logs/rd45-665c19c/rd45b-run2.log`: log of the run
- `logs/rd45-665c19c/rd45b-run3.log`: log of the run
- `logs/rd45-665c19c/rd45b-run4.log`: log of the run
- `logs/rd45-665c19c/rd45b-run5.log`: log of the run
- `logs/rd45-665c19c/rd45b.cmd`: log of the run
- `logs/rd45-665c19c/run-rd45.cmd`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 8 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-14_130137Z_node-python_665c19c-3`
