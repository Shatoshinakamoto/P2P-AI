# 2026-11-14_123320Z_node-cpp_13f8b01 — C++ node build and ctest on Windows

- **Date (UTC) / duration:** 2026-11-14T12:33:20Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** 13f8b01 / not recorded
- **Area / components under test:** node-cpp (build test)
- **Machine:** user PC (Windows)

## What was tested and why

C++ node build and ctest on Windows

## How it was run

Fresh bundle clone (autocrlf=true) of main 13f8b01c on the Windows PC, Go 1.27.3, Python 3.12.0, Node 24.21, cargo 1.99.1; no Docker. Command: cmake -G Ninja; ctest in P2P-AI-Nodes/CPP

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `/mnt/project-files/history-in/toolkits/rd44-13f8b01` on 2026-11-14T12:33:20Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

100% tests passed, rc=0.

passed 1, failed 0, skipped not counted.

## Failures and analysis

none

## Verdict: pass

ctest ok.

## How to reproduce

Clone 13f8b01c on Windows and run: cmake -G Ninja; ctest in P2P-AI-Nodes/CPP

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

Check this folder: `python3 scripts/history_test.py verify 2026-11-14_123320Z_node-cpp_13f8b01`
