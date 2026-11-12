# 2026-11-12_081818Z_peer-node_28ea851 — setup.ps1 -Web argument checks on Windows PowerShell 5.1

- **Date (UTC) / duration:** 2026-11-12T08:18:18Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** 28ea85157b3dca7be5e69382a9260a705c06dfe0 / not recorded
- **Area / components under test:** peer-node (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

Check that setup.ps1 refuses -Web bad and -Lang python -Web docs with exit code 2 (PR #344).

## How it was run

Windows PowerShell 5.1, dummy https gateway URL, key and token file; no gateway is contacted before these checks.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs` on 2026-11-12T09:51:45Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

-Web bad: exit 2, '-Web must be docs or open'. -Lang python -Web docs: exit 2, '-Web needs -Lang go'.

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

None.

## Verdict: pass

Both refused with the right message.

## How to reproduce

Check out commit `28ea85157b3d` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/peer/rd9-setup-pyweb.log`: log of the run
- `logs/peer/rd9-setup-webbad.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_081818Z_peer-node_28ea851`
