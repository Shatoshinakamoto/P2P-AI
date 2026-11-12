# 2026-11-12_061038Z_gateway_1e01729 — Windows Go tests, govulncheck and fs-workspace node tests (round rd8)

- **Date (UTC) / duration:** 2026-11-12T06:10:38Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** 1e01729ecaa348b1d4e0450450f14a7a6eaf2315 / not recorded
- **Area / components under test:** gateway (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

Go vet and test for gateway and node on Windows, govulncheck, and the fs-workspace node tests including workspace_diff (PR #339).

## How it was run

Windows PC, host Go 1.27.3 with no GOTOOLCHAIN override.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs` on 2026-11-12T07:29:47Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Gateway and node Go tests ok; fs-workspace node tests pass.

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

govulncheck finds GO-2026-6859 (net/http, fixed in go1.27.4) in gateway and node because the host Go is 1.27.3; the rd7 run with GOTOOLCHAIN=go1.27.4 was clean. Updating the host Go is the user's step.

## Verdict: partial

Tests pass; the scan finding is the known host toolchain version.

## How to reproduce

Check out commit `1e01729ecaa3` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/gw/rd8-clone.log`: log of the run
- `logs/gw/rd8-done.txt`: log of the run
- `logs/gw/rd8-env.log`: log of the run
- `logs/gw/rd8-fsws-node.log`: log of the run
- `logs/gw/rd8-govuln-gw.log`: log of the run
- `logs/gw/rd8-govuln-node.log`: log of the run
- `logs/gw/rd8-gw-go.log`: log of the run
- `logs/gw/rd8-hash.txt`: log of the run
- `logs/gw/rd8-node-go.log`: log of the run
- `logs/gw/rd8-sha.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_061038Z_gateway_1e01729`
