# 2026-11-14_131214Z_node-python_e449bea — test_manager_control.py repeated 10 times on Windows after the early-refusal body drain

- **Date (UTC) / duration:** 2026-11-14T13:12:14Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** e449bea / PR #474
- **Area / components under test:** node-python (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

test_manager_control.py repeated 10 times on Windows after the early-refusal body drain

## How it was run

Fresh bundle clone (autocrlf=true) of e449bea5 on the Windows PC, Python 3.12.0, no Docker. Command: python -m pytest -q tests/test_manager_control.py, 10 runs

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `/mnt/project-files/history-in/toolkits/rd46-e449bea` on 2026-11-14T13:12:14Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

9 runs: 53 passed, 3 skipped. Run 2: 1 failed, 52 passed.

passed 9, failed 1, skipped not counted.

## Failures and analysis

tests/test_manager_control.py::test_post_body_limits line 118 (an oversize POST expecting 413): ConnectionAbortedError WinError 10053. The earlier rd45b run 5 on 665c19cf failed in this same test, so the remaining intermittent abort is the oversize-body 413 path, not the 403 path the fix covers (an oversize body cannot be drained within the 64 KiB cap).

## Verdict: partial

One intermittent failure in 10 runs (same rate as before); the 403 test passed in all 10 runs.

## How to reproduce

Clone e449bea5 on Windows and run: python -m pytest -q tests/test_manager_control.py, 10 runs

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/rd46-e449bea/about.txt`: log of the run
- `logs/rd46-e449bea/rd46-clone.log`: log of the run
- `logs/rd46-e449bea/rd46-env.log`: log of the run
- `logs/rd46-e449bea/rd46-mc-run1.log`: log of the run
- `logs/rd46-e449bea/rd46-mc-run10.log`: log of the run
- `logs/rd46-e449bea/rd46-mc-run2.log`: log of the run
- `logs/rd46-e449bea/rd46-mc-run3.log`: log of the run
- `logs/rd46-e449bea/rd46-mc-run4.log`: log of the run
- `logs/rd46-e449bea/rd46-mc-run5.log`: log of the run
- `logs/rd46-e449bea/rd46-mc-run6.log`: log of the run
- `logs/rd46-e449bea/rd46-mc-run7.log`: log of the run
- `logs/rd46-e449bea/rd46-mc-run8.log`: log of the run
- `logs/rd46-e449bea/rd46-mc-run9.log`: log of the run
- `logs/rd46-e449bea/rd46-pip.log`: log of the run
- `logs/rd46-e449bea/rd46-python.log`: log of the run
- `logs/rd46-e449bea/rd46-sha.txt`: log of the run
- `logs/rd46-e449bea/run-rd46.cmd`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 12 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-14_131214Z_node-python_e449bea`
