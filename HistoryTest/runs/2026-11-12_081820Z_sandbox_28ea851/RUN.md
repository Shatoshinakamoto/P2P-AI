# 2026-11-12_081820Z_sandbox_28ea851 — Sandbox smoke WITH run inputs for the python, typescript and rust nodes

- **Date (UTC) / duration:** 2026-11-12T08:18:20Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** 28ea85157b3dca7be5e69382a9260a705c06dfe0 / not recorded
- **Area / components under test:** sandbox (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

Run the sandbox smoke without SMOKE_SANDBOX_NO_INPUTS against a real dev-core-debian12 runner for each node language that now supports inputs_v1 (PRs #358, #359, #360).

## How it was run

Windows PC, Docker Desktop, compose projects rd9-python, rd9-typescript and rd9-rust one after the other, no host ports.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs` on 2026-11-12T09:51:46Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

51/51 checks passed for each of python, typescript and rust.

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

None.

## Verdict: pass

All checks passed.

## How to reproduce

Check out commit `28ea85157b3d` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/sbx/rd9-genenv0.log`: log of the run
- `logs/sbx/rd9-sbx-python-node.log`: log of the run
- `logs/sbx/rd9-sbx-python.log`: log of the run
- `logs/sbx/rd9-sbx-rust-node.log`: log of the run
- `logs/sbx/rd9-sbx-rust.log`: log of the run
- `logs/sbx/rd9-sbx-typescript-node.log`: log of the run
- `logs/sbx/rd9-sbx-typescript.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_081820Z_sandbox_28ea851`
