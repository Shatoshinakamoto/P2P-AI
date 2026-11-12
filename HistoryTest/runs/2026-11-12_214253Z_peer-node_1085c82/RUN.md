# 2026-11-12_214253Z_peer-node_1085c82 — setup.ps1 PC check against a TLS gateway with the gateway relay: 79 of 79

- **Date (UTC) / duration:** 2026-11-12T21:42:53Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** 1085c82 / PR #460
- **Area / components under test:** peer-node (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

Rerun of scripts/setup-ps1-pc-check.sh --multi-os for PR 460 after the check was updated: -Lang rust with -CaFile is accepted, gets the direct layout (compose.direct-gateway.yml) and the warning.

## How it was run

Fresh bundle clone of 1085c822, started through explorer.exe (medium integrity), Windows PowerShell 5.1.26100 and PowerShell 7.7.0, Docker 29.9.2, Python 3.12.0, host Ollama llama3.2:1b, three sandbox images. Harness as in rd42.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `/mnt/project-files/history-in/toolkits/rd43-1085c82` on 2026-11-12T21:42:53Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

RESULT: 79 passed, 0 failed, exit 0 (both editions). Relay checks, single node attach and chat, three OSes, and the new rust checks all pass. No compose projects left after the run.

passed 79, failed 0, skipped not counted.

## Failures and analysis

none

## Verdict: pass

All checks pass.

## How to reproduce

Clone 1085c822 on the PC and run bash scripts/setup-ps1-pc-check.sh --multi-os in Git Bash; harness files are in logs/.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/rd43-1085c82/about.txt`: log of the run
- `logs/rd43-1085c82/rd43-check.log`: log of the run
- `logs/rd43-1085c82/rd43-clone.log`: log of the run
- `logs/rd43-1085c82/rd43-composels-after.log`: log of the run
- `logs/rd43-1085c82/rd43-composels-before.log`: log of the run
- `logs/rd43-1085c82/rd43-env.log`: log of the run
- `logs/rd43-1085c82/rd43-sha.txt`: log of the run
- `logs/rd43-1085c82/rd43.sh`: log of the run
- `logs/rd43-1085c82/run-rd43.cmd`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 2 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_214253Z_peer-node_1085c82`
