# 2026-11-12_065015Z_peer-node_1e01729 — setup.ps1 argument checks and sandbox session e2e, first attempt (invalid)

- **Date (UTC) / duration:** 2026-11-12T06:50:15Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** 1e01729ecaa348b1d4e0450450f14a7a6eaf2315 / not recorded
- **Area / components under test:** peer-node (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

Check that setup.ps1 -Web bad and -Lang python -Web docs exit 2, and run scripts/sandbox-session-e2e.sh.

## How it was run

Windows PC, PowerShell 5.1 and bash.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs` on 2026-11-12T07:29:47Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

setup.ps1 attempts exited 2 but because of an invalid -GatewayUrl, not because of the checked option. sandbox-session-e2e.sh did not run.

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

Harness faults: the batch script on the PC was not the final version (the setup checks ran without the dummy gateway arguments), and 'bash' resolved to the WSL launcher which has no distribution, so the e2e script never started. Not a product result.

## Verdict: invalid

Wrong checks ran; to be re-run.

## How to reproduce

Check out commit `1e01729ecaa3` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/peer/rd8-sessions-e2e.log`: log of the run
- `logs/peer/rd8-setup-nostart.log`: log of the run
- `logs/peer/rd8-setup-pyweb.log`: log of the run
- `logs/peer/rd8-setup-webbad.log`: log of the run
- `logs/peer/rd8-setup-webdocs.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_065015Z_peer-node_1e01729`
