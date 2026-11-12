# 2026-11-12_123000Z_node-go_08f6958 — Windows go test of the Go node with the model worker (round rd16)

- **Date (UTC) / duration:** 2026-11-12T12:30:00Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** 08f6958 / not recorded
- **Area / components under test:** node-go (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

Go node unit tests on Windows, covering the background model worker (#386).

## How it was run

go test ./... -count=1 in P2P-AI-Nodes/Go.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs` on 2026-11-12T12:39:50Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

All packages ok (internal/node 31.1 s), rc=0.

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

none

## Verdict: pass

all ok

## How to reproduce

Check out commit `08f6958` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/nodego/rd16-env.log`: log of the run
- `logs/nodego/rd16-node-go.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_123000Z_node-go_08f6958`
