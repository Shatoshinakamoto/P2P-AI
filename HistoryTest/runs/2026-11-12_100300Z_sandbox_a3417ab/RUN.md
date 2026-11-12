# 2026-11-12_100300Z_sandbox_a3417ab — Sandbox smoke with run inputs, all five nodes (round rd10)

- **Date (UTC) / duration:** 2026-11-12T10:03:00Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** a3417ab / not recorded
- **Area / components under test:** sandbox (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

Sandbox job smoke with run inputs against the real dev-core-debian12 runner, one project per node language.

## How it was run

SMOKE_SANDBOX=1, SMOKE_SANDBOX_NO_INPUTS=0, SANDBOX_TOOLKIT=dev-core-debian12; NODE_LANG go, python, typescript, rust, cpp in separate compose projects.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs` on 2026-11-12T10:18:51Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

51/51 checks passed for each of go, python, typescript, rust and cpp (255/255).

passed 255, failed 0, skipped not counted.

## Failures and analysis

none

## Verdict: pass

all five nodes passed with inputs

## How to reproduce

Check out commit `a3417ab` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/sbx/rd10-sbx-cpp.log`: log of the run
- `logs/sbx/rd10-sbx-go.log`: log of the run
- `logs/sbx/rd10-sbx-python.log`: log of the run
- `logs/sbx/rd10-sbx-rust.log`: log of the run
- `logs/sbx/rd10-sbx-typescript.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_100300Z_sandbox_a3417ab`
