# 2026-11-12_074500Z_peer-node_1e01729 — setup.ps1 PC check, first full run on main: node advertises the host's own model

- **Date (UTC) / duration:** 2026-11-12T07:45:00Z / not recorded
- **Requested by / task or thread:** Close enterprise-release gaps with PC Docker tests
- **Commit / branch / PR:** 1e01729e / local/setup-ps1-pc-check
- **Area / components under test:** peer-node (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

Plan steps 1-5 with Windows PowerShell 5.1 on main (harness from local/setup-ps1-pc-check).

## How it was run

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `PC scratch folder of this thread` on 2026-11-12T08:16:47Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

17 passed, 3 failed. Refusals, start, ACL and no-token-in-.env passed. Failed: TLS protocol line not parsed and a false 'published port' (harness), and 'node did not attach' (the harness's Windows curl could not check revocation for the test CA).

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

Product fault seen in the kept stack: GET /v1/admin/nodes/attached listed the node with models ['qwen2.5:3b'], the model the PC owner had loaded on the host Ollama, instead of the configured llama3.2:1b. The Go node advertised every loaded model, so auto_load never loaded llama3.2:1b and Reconcile could unload the owner's model. Fixed in f3c90869.

## Verdict: fail

three checks failed; one product fault found

## How to reproduce

Check out commit `1e01729e` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/pc1.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_074500Z_peer-node_1e01729`
