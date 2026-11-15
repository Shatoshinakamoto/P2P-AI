# 2026-11-15_140747Z_perf_d2491a3 — Embedding retrieval check on this repo, embedding model beside the coding model (step 4)

- **Date (UTC) / duration:** 2026-11-15T14:07:47Z / 647.0 s
- **Requested by / task or thread:** Optimize GPU model and test runs
- **Commit / branch / PR:** d2491a3 / 496
- **Area / components under test:** perf (eval test)
- **Machine:** user PC (Windows)

## What was tested and why

Does meaning-based (embedding) search find the right file more often than keyword search, and how fast can code be indexed on the RX 7900 XT with the coding model loaded at the same time? Sizes indexing of 100 to 500 MB codebases.

## How it was run

retrieval-run.ps1 -Shared: bench Ollama on 127.0.0.1:11600 (flash attention on, q8_0, MAX_LOADED_MODELS=2); qwen2.5-coder:7b loaded first at 16K context, then retrieval_bench.py over main d2491a3 code (P2P-AI-Gateways, deploy, scripts; no tests): 2,119 chunks of 60 lines, 5.3 MB; 20 hand-written questions with a known right file; BM25 vs cosine vs reciprocal rank fusion (k=60). Standalone mirror of the gateway pool's method, not the gateway code.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\gpu\out\20261115_140747-retrieval` on 2026-11-15T14:19:17Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

embeddinggemma-2:latest (0.49 GB VRAM): indexed 5.3 MB in 65.8 s (4.84 MB/min); right file in top 5: keyword 18/20, embeddings 17/20, hybrid 18/20; top 1: 13/11/13; 137 ms per question. qwen3-embedding:8b (7.8 GB VRAM): 550.8 s (0.58 MB/min, 8.4x slower); top 5: keyword 18, embeddings 16, hybrid 19; top 1: 13/12/12; 496 ms per question. Both embedding models ran with the coder loaded (5.2 GB) on the same card. Estimate at the embeddinggemma rate: 100 MB about 21 min, 500 MB about 1.7 h of indexing.

passed not counted, failed not counted, skipped not counted; duration 647.0 s.

## Failures and analysis

No failure. Note: the owner's own Ollama had no model loaded when the run started (owner-ollama-ps-at-start.json); it was not re-checked during the run. Keyword search is already strong here because file names and comments are descriptive; 20 questions is a small set.

## Verdict: pass

No reason recorded.

## How to reproduce

Check out commit `d2491a3` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/step4/owner-ollama-ps-at-start.json`: log of the run
- `logs/step4/ps.jsonl`: log of the run
- `logs/step4/result-embeddinggemma_2_latest.json`: log of the run
- `logs/step4/result-qwen3_embedding_8b.json`: log of the run
- `logs/step4/retrieval-run.ps1`: log of the run
- `logs/step4/retrieval_bench.py`: log of the run
- `logs/step4/retrieval_queries.json`: log of the run
- `logs/step4/run.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_140747Z_perf_d2491a3`
