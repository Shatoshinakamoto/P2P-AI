# 2026-11-12_131200Z_pull-heartbeat_756743c-3 — Pull heartbeat e2e, typescript node on Windows (round rd18)

- **Date (UTC) / duration:** 2026-11-12T13:12:00Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** 756743c / not recorded
- **Area / components under test:** pull-heartbeat (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

scripts/pull_heartbeat_e2e.py --node typescript: the node must stay online in the gateway while a model pull runs (background model worker, NODE-SPEC 3.2).

## How it was run

Plain loopback processes on Windows 11: Go gateway, mock Ollama with a 60 s slow pull, gateway heartbeat timeout 6 s, admin /api/pull of mock-big:70b; /v1/status sampled each second. No Docker.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs` on 2026-11-12T13:25:04Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

6/6 checks passed; pull succeeded in about 62 s and the node was online in every sample (about 62 samples, 0 offline); the model was listed afterwards.

passed 6, failed 0, skipped not counted.

## Failures and analysis

none

## Verdict: pass

all checks passed

## How to reproduce

Check out commit `756743c` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/typescript/rd18-env.log`: log of the run
- `logs/typescript/rd18-npmci.log`: log of the run
- `logs/typescript/rd18-typescript.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_131200Z_pull-heartbeat_756743c-3`
