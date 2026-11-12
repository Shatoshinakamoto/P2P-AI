# 2026-11-12_125000Z_pull-heartbeat_756743c — Pull heartbeat e2e first attempt on Windows (round rd17, setup error)

- **Date (UTC) / duration:** 2026-11-12T12:50:00Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** 756743c / not recorded
- **Area / components under test:** pull-heartbeat (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

First run of scripts/pull_heartbeat_e2e.py for the five nodes on Windows.

## How it was run

run-rd17.cmd with MSYS2 mingw64 first on PATH.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs` on 2026-11-12T13:25:04Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Exit 2 for every node: 'timed out after 20 s waiting for: mock Ollama' (the MSYS2 python was used; pip missing); TypeScript: npm ci not run.

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

Test setup error on the PC (PATH order, missing npm ci), not a product result. Fixed in rd18.

## Verdict: invalid

harness setup invalid

## How to reproduce

Check out commit `756743c` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/r17/rd17-cpp.log`: log of the run
- `logs/r17/rd17-cppbuild.log`: log of the run
- `logs/r17/rd17-env.log`: log of the run
- `logs/r17/rd17-go.log`: log of the run
- `logs/r17/rd17-pip.log`: log of the run
- `logs/r17/rd17-python.log`: log of the run
- `logs/r17/rd17-rust.log`: log of the run
- `logs/r17/rd17-typescript.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_125000Z_pull-heartbeat_756743c`
