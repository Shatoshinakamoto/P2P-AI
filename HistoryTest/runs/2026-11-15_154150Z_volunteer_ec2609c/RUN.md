# 2026-11-15_154150Z_volunteer_ec2609c — Hardware profile on the PC's own Ollama: apply, embedding model, restore (rs5)

- **Date (UTC) / duration:** 2026-11-15T15:41:50Z / 160.0 s
- **Requested by / task or thread:** restructure thread
- **Commit / branch / PR:** ec2609ce / 493
- **Area / components under test:** volunteer (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

Final rerun after the rs3 and rs4 fixes: --apply-ollama-settings on the owner's host Ollama, the gpu-large embedding model served through the own gateway, and the restore of the owner's settings.

## How it was run

rs5-apply.sh (as rs4, plus GATEWAY_CONTEXT_POOL_SIZE from .env); rs5_embed.py asks the gateway for embeddings of 2 texts with model embeddinggemma:latest. Source rs5-src-ec2609ce.tar.gz, SHA-256 checked with certutil; the owner's Ollama had no model loaded before the run.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Apply: server config FLASH_ATTENTION true, KV_CACHE_TYPE q8_0, NUM_PARALLEL 2, KEEP_ALIVE 15m and MAX_LOADED_MODELS 6 kept. Profile gpu-large from 20 GB; P2P_NODE_MODELS qwen2.5-coder:7b,embeddinggemma:latest; pool on, size standard. Stack check 4 of 4 (chat 2447 ms). Node advertised both models; embeddings 200 with 2 vectors of 768 dims; /api/ps: embeddinggemma:latest (context 2048) and qwen2.5-coder:7b (context 16384). All-addresses warning shown (the owner's Ollama listens on 0.0.0.0, set before this work). Restore: user settings removed, saved file removed, server config NUM_PARALLEL 6, flash attention off, KEEP_ALIVE 15m, MAX_LOADED_MODELS 6, as before the test; nothing left loaded; bench-ollama-models volume untouched.

passed 9, failed 0, skipped not counted; duration 160.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Extract rs5-src-ec2609ce.tar.gz to D:\p2p-ai-ci\rs5 and run 'C:\Program Files\Git\bin\bash.exe' D:/p2p-ai-ci/rs5-apply.sh.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/rs5-apply.sh`: other evidence
- `artifacts/rs5_embed.py`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/rs5-apply.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_154150Z_volunteer_ec2609c`
