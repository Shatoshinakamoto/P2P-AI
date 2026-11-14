# 2026-11-14_123320Z_node-python_13f8b01 — Python node suite on Windows

- **Date (UTC) / duration:** 2026-11-14T12:33:20Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** 13f8b01 / not recorded
- **Area / components under test:** node-python (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

Python node suite on Windows

## How it was run

Fresh bundle clone (autocrlf=true) of main 13f8b01c on the Windows PC, Go 1.27.3, Python 3.12.0, Node 24.21, cargo 1.99.1; no Docker. Command: python -m pytest -q tests in P2P-AI-Nodes/Python

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `/mnt/project-files/history-in/toolkits/rd44-13f8b01` on 2026-11-14T12:33:20Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

806 passed, 3 failed, 40 skipped in 156s. The interpreter-exit crash seen in rd38 did not recur.

passed 806, failed 3, skipped not counted.

## Failures and analysis

tests/test_packaging_entry.py::MacosDefaults (3 tests) fail on Windows: macOS paths are built with Windows path joins (backslashes); test-side platform assumption, unchanged since rd38.

## Verdict: fail

3 known Windows-only test failures.

## How to reproduce

Clone 13f8b01c on Windows and run: python -m pytest -q tests in P2P-AI-Nodes/Python

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/rd44-13f8b01/about.txt`: log of the run
- `logs/rd44-13f8b01/rd44-cargo.log`: log of the run
- `logs/rd44-13f8b01/rd44-clients-go.log`: log of the run
- `logs/rd44-13f8b01/rd44-cpp.log`: log of the run
- `logs/rd44-13f8b01/rd44-embed-cpp.log`: log of the run
- `logs/rd44-13f8b01/rd44-embed-go.log`: log of the run
- `logs/rd44-13f8b01/rd44-embed-python.log`: log of the run
- `logs/rd44-13f8b01/rd44-embed-rust.log`: log of the run
- `logs/rd44-13f8b01/rd44-embed-typescript.log`: log of the run
- `logs/rd44-13f8b01/rd44-env.log`: log of the run
- `logs/rd44-13f8b01/rd44-gw-go.log`: log of the run
- `logs/rd44-13f8b01/rd44-node-go.log`: log of the run
- `logs/rd44-13f8b01/rd44-nonelev-whoami.integrity.txt`: log of the run
- `logs/rd44-13f8b01/rd44-osscripts.log`: log of the run
- `logs/rd44-13f8b01/rd44-pip.log`: log of the run
- `logs/rd44-13f8b01/rd44-pip2.log`: log of the run
- `logs/rd44-13f8b01/rd44-python.log`: log of the run
- `logs/rd44-13f8b01/rd44-sandbox.log`: log of the run
- `logs/rd44-13f8b01/rd44-sdk-go.log`: log of the run
- `logs/rd44-13f8b01/rd44-sha.txt`: log of the run
- `logs/rd44-13f8b01/rd44-ts-npmci.log`: log of the run
- `logs/rd44-13f8b01/rd44-ts.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 2 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-14_123320Z_node-python_13f8b01`
