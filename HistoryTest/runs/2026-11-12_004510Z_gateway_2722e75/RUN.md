# 2026-11-12_004510Z_gateway_2722e75 — Windows Go vet and tests, gateway and node (round rd7)

- **Date (UTC) / duration:** 2026-11-12T00:45:10Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** 2722e7518a15567eb087fbe8bc67b993b4e1ea60 / not recorded
- **Area / components under test:** gateway (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

Go vet and go test for the gateway and the node on Windows after the diagnostics fix (#322) and web, code-nav and docs tools.

## How it was run

Windows PC, host Go 1.27.3.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs` on 2026-11-12T02:17:10Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Gateway tests ok (federation-hub, contextpool, gateway 91 s, uploads); node tests ok (egress, node, webrunner).

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

None.

## Verdict: pass

All checks passed.

## How to reproduce

Check out commit `2722e7518a15` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/gw/rd7-gw-go.log`: log of the run
- `logs/gw/rd7-node-go.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_004510Z_gateway_2722e75`
