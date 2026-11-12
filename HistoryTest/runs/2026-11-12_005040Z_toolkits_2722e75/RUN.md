# 2026-11-12_005040Z_toolkits_2722e75 — Toolkits e2e (qwen2.5:3b) and edit/compose/snapshot extra checks after the diagnostics fix

- **Date (UTC) / duration:** 2026-11-12T00:50:40Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** 2722e7518a15567eb087fbe8bc67b993b4e1ea60 / not recorded
- **Area / components under test:** toolkits (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

Re-run of the tkpc section C with P2P_NODE_MCP_NODE_PATH set, covering the seven diagnostics checkers via smoke_toolkits.

## How it was run

Windows PC, host Ollama qwen2.5:3b, P2P_NODE_RAM_GB=64, bundled stack on main 2722e751.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs` on 2026-11-12T02:17:10Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

toolkits-e2e 41/41; tkpc_extra 23/23 (apply_patch, lint gate, compose_check, diagnostics, run_python, snapshots).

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
- `logs/tk/rd7-e2e.log`: log of the run
- `logs/tk/rd7-extra.log`: log of the run
- `logs/tk/rd7-genenv2.log`: log of the run
- `logs/tk/rd7-pull.log`: log of the run
- `logs/tk/rd7-stack.log`: log of the run
- `logs/tk/rd7-up.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_005040Z_toolkits_2722e75`
