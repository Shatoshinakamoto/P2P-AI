# 2026-11-12_075900Z_peer-node_1e01729 — setup.ps1 on Windows against a TLS gateway, first full run: node advertises the host's own models

- **Date (UTC) / duration:** 2026-11-12T07:59:00Z / not recorded
- **Requested by / task or thread:** Close enterprise-release gaps with PC Docker tests
- **Commit / branch / PR:** 1e01729e / local/setup-ps1-pc-check
- **Area / components under test:** peer-node (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

docs/testing/setup-ps1-pc-check-plan.md steps 1-5 with Windows PowerShell 5.1, gateway and node as two Compose projects on one PC (scripts/setup-ps1-pc-check.sh).

## How it was run

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `PC scratch folder of this thread` on 2026-11-12T08:16:25Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

24 passed, 4 failed. All refusals, the start, ACLs, no published ports and attachment passed. The chat checks failed with 400 (a harness fault: Python's CRLF left a carriage return in the API key).

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

Product fault found while debugging: the Go node advertised the model the PC owner had loaded on the shared host Ollama (qwen2.5:3b) instead of its configured llama3.2:1b, so auto_load never loaded llama3.2:1b and Reconcile could unload the owner's model. Fixed in f3c90869 (loaded() keeps only allowed models). Harness faults fixed afterwards: CR in Python output, Windows curl revocation lookup, openssl subject path conversion.

## Verdict: fail

four checks failed; one product fault found

## How to reproduce

Check out commit `1e01729e` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/pc2.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_075900Z_peer-node_1e01729`
