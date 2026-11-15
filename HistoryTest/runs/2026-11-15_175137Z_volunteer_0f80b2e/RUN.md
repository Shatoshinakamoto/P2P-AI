# 2026-11-15_175137Z_volunteer_0f80b2e — PR 493 rebased on main 83ba73f: volunteer stack on the PC (rs6)

- **Date (UTC) / duration:** 2026-11-15T17:51:37Z / 150.0 s
- **Requested by / task or thread:** restructure thread
- **Commit / branch / PR:** 0f80b2eb / 493
- **Area / components under test:** volunteer (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

After the rebase on #495 and #496: the volunteer stack with the host Ollama and the auto profile, embeddings through the gateway, and #496's GATEWAY_CONTEXT_POOL_SIZE reaching the gateway. No --apply-ollama-settings, so the owner's Ollama settings were not changed.

## How it was run

rs6-stack.sh in Git Bash: setup.sh --force; .env and gateway env; compose ps; volunteer_stack_check.py; rs5_embed.py; compose down; unload our models. Source rs6-src-0f80b2eb.tar.gz. A cleanup check (rs6-cleanup.cmd) read /api/ps afterwards.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Profile gpu-large; P2P_NODE_MODELS qwen2.5-coder:7b,embeddinggemma:latest; GATEWAY_CONTEXT_POOL_SIZE standard in .env and in the gateway container; gateway, guard and sandbox healthy, node running; stack check 4 of 4 (chat 3882 ms); node advertised both models; embeddings 200, 2 vectors of 768 dims; down exit 0. embeddinggemma was still listed 3 s after its unload call; the cleanup check a minute later showed nothing loaded on the owner's Ollama.

passed 6, failed 0, skipped not counted; duration 150.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Copy rs6-src-0f80b2eb.tar.gz and rs6-stack.sh to D:\p2p-ai-ci and run 'C:\Program Files\Git\bin\bash.exe' D:/p2p-ai-ci/rs6-stack.sh.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/rs6-stack.sh`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/rs6-cleanup.txt`: log of the run
- `logs/rs6-stack.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_175137Z_volunteer_0f80b2e`
