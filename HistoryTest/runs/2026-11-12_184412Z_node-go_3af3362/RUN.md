# 2026-11-12_184412Z_node-go_3af3362 — Go node tests on Windows after go.mod move to go 1.27.0

- **Date (UTC) / duration:** 2026-11-12T18:44:12Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** 3af3362 / not recorded
- **Area / components under test:** node-go (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

Go node tests on Windows after go.mod move to go 1.27.0

## How it was run

Fresh bundle clone (autocrlf=true) of main 3af33624 on the Windows PC, host Go 1.27.3, go.mod says go 1.27.0, no Docker. Command: go test -count=1 ./... in P2P-AI-Nodes/Go

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `/mnt/project-files/history-in/toolkits/rd36-3af3362` on 2026-11-12T18:44:12Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

8 packages ok (p2pegress, p2psandbox, composebroker, egress, node, sandbox, webrunner), rc=0.

passed 8, failed 0, skipped not counted.

## Failures and analysis

none

## Verdict: pass

All pass, rc=0.

## How to reproduce

Clone main at 3af33624 on Windows and run: go test -count=1 ./... in P2P-AI-Nodes/Go

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/rd36-3af3362/about.txt`: log of the run
- `logs/rd36-3af3362/rd36-clients-go.log`: log of the run
- `logs/rd36-3af3362/rd36-clone.log`: log of the run
- `logs/rd36-3af3362/rd36-env.log`: log of the run
- `logs/rd36-3af3362/rd36-node-go.log`: log of the run
- `logs/rd36-3af3362/rd36-sdk-go.log`: log of the run
- `logs/rd36-3af3362/rd36-sha.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_184412Z_node-go_3af3362`
