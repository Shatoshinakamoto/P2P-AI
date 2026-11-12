# 2026-11-12_213251Z_peer-node_7b393c2 — setup.ps1 PC check against a TLS gateway with the gateway relay: 73 of 77

- **Date (UTC) / duration:** 2026-11-12T21:32:51Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** 7b393c2 / PR #460
- **Area / components under test:** peer-node (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

scripts/setup-ps1-pc-check.sh --multi-os against a local TLS gateway (throwaway CA, host Ollama llama3.2:1b, three sandbox images), for PR 460: the peer node reaches its gateway only through the gateway relay; setup.ps1 has -GatewayOnLan.

## How it was run

Fresh bundle clone of 7b393c28, started through explorer.exe (medium integrity), Windows PowerShell 5.1.26100 and PowerShell 7.7.0, Docker 29.9.2, Python 3.12.0. Same command as the 084500Z run (65/65).

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `/mnt/project-files/history-in/toolkits/rd42-7b393c2` on 2026-11-12T21:32:51Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

RESULT: 73 passed, 4 failed (powershell and pwsh, 2 each). New checks pass in both editions: gateway-relay running, node networks, relay networks, .env relay lines, single node attaches and chats, three OSes. Compose projects after the run: none left.

passed 73, failed 4, skipped not counted.

## Failures and analysis

In both editions: '-Lang rust with -CaFile (exit 0)' and 'a refused run wrote .env'. The check still expects a refusal, but PR 450 made setup.ps1 accept -CaFile and -Pin with -Lang rust, so the run exits 0 and writes .env. Test expectation is stale (scripts/setup-ps1-pc-check.sh lines 171-173), not a setup.ps1 fault.

## Verdict: partial

All product checks pass; 4 failures come from one outdated expectation in the check script.

## How to reproduce

Clone 7b393c28 on the PC and run bash scripts/setup-ps1-pc-check.sh --multi-os in Git Bash with Ollama llama3.2:1b and the sandbox images present; see the harness files in logs/.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/rd42-7b393c2/about.txt`: log of the run
- `logs/rd42-7b393c2/rd42-check.log`: log of the run
- `logs/rd42-7b393c2/rd42-clone.log`: log of the run
- `logs/rd42-7b393c2/rd42-composels-after.log`: log of the run
- `logs/rd42-7b393c2/rd42-composels-before.log`: log of the run
- `logs/rd42-7b393c2/rd42-env.log`: log of the run
- `logs/rd42-7b393c2/rd42-sha.txt`: log of the run
- `logs/rd42-7b393c2/rd42.sh`: log of the run
- `logs/rd42-7b393c2/run-rd42.cmd`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 2 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_213251Z_peer-node_7b393c2`
