# 2026-11-12_184412Z_clients-go_3af3362-2 — Go client SDK e2e on Windows (TLS, 0600 check skipped on Windows)

- **Date (UTC) / duration:** 2026-11-12T18:44:12Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** 3af3362 / not recorded
- **Area / components under test:** clients-go (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

Go client SDK e2e on Windows (TLS, 0600 check skipped on Windows)

## How it was run

Fresh bundle clone (autocrlf=true) of main 3af33624 on the Windows PC, host Go 1.27.3, go.mod says go 1.27.0, no Docker. Command: python scripts/client_sdk_e2e.py --client go

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `/mnt/project-files/history-in/toolkits/rd36-3af3362` on 2026-11-12T18:44:12Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

25 passed, 0 failed, rc=0.

passed 25, failed 0, skipped not counted.

## Failures and analysis

none

## Verdict: pass

All pass, rc=0.

## How to reproduce

Clone main at 3af33624 on Windows and run: python scripts/client_sdk_e2e.py --client go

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

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_184412Z_clients-go_3af3362-2`
