# 2026-11-12_100000Z_peer-node_a3417ab — Windows Go node tests and loaded-model filter check on the Python node (round rd10)

- **Date (UTC) / duration:** 2026-11-12T10:00:00Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** a3417ab / not recorded
- **Area / components under test:** peer-node (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

Go node unit tests on Windows, plus a compose check that the gateway lists only the model the Python node serves (PR #367 filter), with qwen2.5:3b loaded in Ollama but not served.

## How it was run

go test ./... in P2P-AI-Nodes/Go; compose project rd10m, rd10_models.py in the toolkits-e2e container, qwen2.5-coder:7b served, qwen2.5:3b loaded by keep_alive.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs` on 2026-11-12T10:18:51Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Go tests ok (internal/node 25.7s). Filter check 3/3: served model listed, other loaded model not listed.

passed 3, failed 0, skipped not counted.

## Failures and analysis

none

## Verdict: pass

all checks passed

## How to reproduce

Check out commit `a3417ab` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/node/rd10-models-node.log`: log of the run
- `logs/node/rd10-models.log`: log of the run
- `logs/node/rd10-node-go.log`: log of the run
- `logs/node/rd10-other-load.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_100000Z_peer-node_a3417ab`
