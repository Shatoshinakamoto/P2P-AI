# 2026-11-14_132337Z_node-python_42f1c12 — Node Manager 413 test fix, 10 repeats + full suite on Windows

- **Date (UTC) / duration:** 2026-11-14T13:23:37Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** 42f1c12 / PR #474
- **Area / components under test:** node-python (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

Verify PR #474 removes intermittent WinError 10053 in test_manager_control.py

## How it was run

run-rd47.cmd: clone, pytest test_manager_control.py x10, full tests suite once

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `/mnt/project-files/history-in/toolkits/rd47-42f1c12` on 2026-11-14T13:23:37Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

10/10 runs: 53 passed 3 skipped. Full suite: 809 passed 41 skipped, 0 failed, but interpreter exited rc=-1073740791 (fatal error at shutdown: daemon threads hold stderr lock).

passed 819, failed 0, skipped not counted.

## Failures and analysis

No test failed. Process crash at interpreter shutdown after the suite finished.

## Verdict: partial

Verdict partial because of non-zero exit at shutdown; test results themselves are clean.

## How to reproduce

bundle rd47 at 42f1c12b, run-rd47.cmd

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/rd47-42f1c12/about.txt`: log of the run
- `logs/rd47-42f1c12/rd47-clone.log`: log of the run
- `logs/rd47-42f1c12/rd47-env.log`: log of the run
- `logs/rd47-42f1c12/rd47-mc-run1.log`: log of the run
- `logs/rd47-42f1c12/rd47-mc-run10.log`: log of the run
- `logs/rd47-42f1c12/rd47-mc-run2.log`: log of the run
- `logs/rd47-42f1c12/rd47-mc-run3.log`: log of the run
- `logs/rd47-42f1c12/rd47-mc-run4.log`: log of the run
- `logs/rd47-42f1c12/rd47-mc-run5.log`: log of the run
- `logs/rd47-42f1c12/rd47-mc-run6.log`: log of the run
- `logs/rd47-42f1c12/rd47-mc-run7.log`: log of the run
- `logs/rd47-42f1c12/rd47-mc-run8.log`: log of the run
- `logs/rd47-42f1c12/rd47-mc-run9.log`: log of the run
- `logs/rd47-42f1c12/rd47-pip.log`: log of the run
- `logs/rd47-42f1c12/rd47-python.log`: log of the run
- `logs/rd47-42f1c12/rd47-sha.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 11 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-14_132337Z_node-python_42f1c12`
