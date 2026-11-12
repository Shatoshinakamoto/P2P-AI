# 2026-11-12_165306Z_clients-go_231ec16-2 — client_sdk_e2e.py --client go (PC, after #432)

- **Date (UTC) / duration:** 2026-11-12T16:53:06Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** 231ec16 / not recorded
- **Area / components under test:** clients-go (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

p2pai CLI against a real gateway and node over TLS; re-run after the 0600 mode check was made Windows-aware (rd27 had 24/25).

## How it was run

python scripts/client_sdk_e2e.py --client go

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `/mnt/project-files/history-in/toolkits/rd28-231ec16` on 2026-11-12T16:53:06Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

25 passed, 0 failed, rc=0.

passed 25, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

python scripts/client_sdk_e2e.py --client go (openssl from Git)

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/rd28-e2e-go.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_165306Z_clients-go_231ec16-2`
