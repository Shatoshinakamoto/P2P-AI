# 2026-11-14_134733Z_node-python_20c981a — Mock Ollama shutdown fix: full Python suite x2 on Windows

- **Date (UTC) / duration:** 2026-11-14T13:47:33Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** 20c981a / PR #477
- **Area / components under test:** node-python (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

Verify PR #477 removes the interpreter shutdown crash (daemon threads in mock Ollama) seen in rd47

## How it was run

run-rd48.cmd: clone bundle, pytest tests twice, check exit code and stderr

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `/mnt/project-files/history-in/toolkits/rd48-20c981a` on 2026-11-14T13:47:33Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Run 1: 809 passed, 41 skipped, rc=0. Run 2: 809 passed, 41 skipped, rc=0. No Fatal Python error in either log.

passed 1618, failed 0, skipped not counted.

## Failures and analysis

none

## Verdict: pass

Both runs exit 0 with no shutdown error, unlike rd47 (rc -1073740791).

## How to reproduce

bundle rd48 at 20c981a4, run-rd48.cmd

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/rd48-20c981a/about.txt`: log of the run
- `logs/rd48-20c981a/rd48-clone.log`: log of the run
- `logs/rd48-20c981a/rd48-done.txt`: log of the run
- `logs/rd48-20c981a/rd48-env.log`: log of the run
- `logs/rd48-20c981a/rd48-pip.log`: log of the run
- `logs/rd48-20c981a/rd48-python-run1.log`: log of the run
- `logs/rd48-20c981a/rd48-python-run2.log`: log of the run
- `logs/rd48-20c981a/rd48-sha.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 2 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-14_134733Z_node-python_20c981a`
