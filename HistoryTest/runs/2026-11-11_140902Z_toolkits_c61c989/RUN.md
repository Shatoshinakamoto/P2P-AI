# 2026-11-11_140902Z_toolkits_c61c989 — Toolkits e2e (real qwen2.5:3b) and edit/compose/snapshot extra checks

- **Date (UTC) / duration:** 2026-11-11T14:09:02Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** c61c989ec16fb479313ee568923d0ae4ec47e16b / not recorded
- **Area / components under test:** toolkits (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

Toolkit e2e with a real small model (context tools, task board approval, OS toolkit) plus tkpc_extra.py for apply_patch, the lint gate, compose_check, diagnostics, run_python and workspace snapshots.

## How it was run

Windows PC, Docker Desktop, bundled stack from main c61c989, host Ollama qwen2.5:3b, P2P_NODE_RAM_GB=64, one compose project.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs` on 2026-11-11T14:54:10Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

toolkits-e2e 33/33 passed. tkpc_extra 6/23 passed (run_python prints 42).

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

tkpc_extra: apply_patch, replace_in_file diagnostics, compose_check and snapshot/restore answered 409 tools_unsupported ('node not approved or does not run workspace tools'); diagnostics python gave 400 invalid_argument. Sent to the toolkit thread to diagnose.

## Verdict: partial

E2E passed; the extra checks failed because the node did not accept those workspace tools in that stack.

## How to reproduce

Check out commit `c61c989ec16f` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/tk/tkpc-done.txt`: log of the run
- `logs/tk/tkpc-e2e.log`: log of the run
- `logs/tk/tkpc-extra.log`: log of the run
- `logs/tk/tkpc-hash.txt`: log of the run
- `logs/tk/tkpc-sha.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_140902Z_toolkits_c61c989`
