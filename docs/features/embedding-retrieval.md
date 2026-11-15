# Embedding retrieval for Autopilot and large codebases

Status: wiring added 2026-11-15 (Compose pass-through and an eval-harness switch, both off by default). The gateway's dense search itself already existed ([context-pool.md](context-pool.md#embeddings-and-hybrid-search), PR 119).

## 1. Overview

A codebase of 100 to 500 MB is 25 to 130 million tokens, far beyond any model's context. The way to work on it is to keep each task's prompt at 16K to 32K tokens and fill it with the right files, found by search. The gateway's context pool already does keyword (BM25) search, and hybrid keyword plus meaning (embedding) search when an embedding model is set, and Autopilot already adds the pool's top 5 hits to each work run. Until now nothing turned it on: the pool was off in every eval round, nothing built a project's index, and the embedding model setting was not passed through Compose.

## 2. How it works

```mermaid
flowchart LR
  A[eval harness or owner] -->|POST /v1/projects/id/context/build embeddings| G[gateway context pool]
  G -->|chunks| N[node: embed command]
  N -->|embedding model next to the coding model| O[Ollama]
  G -->|BM25 + cosine, fused| I[index and vectors]
  M[Autopilot work run] -->|last user message as query| I
  I -->|top 5 hits as an untrusted tool result| M
```

- `deploy/compose.yml`: `P2P_EMBED_MODEL` (empty by default) is added to the node's served models and becomes the gateway's `GATEWAY_CONTEXT_POOL_EMBED_MODEL`. With it set, `GATEWAY_CONTEXT_POOL` must be `true`, or the gateway refuses to start.
- `deploy/smoke_autopilot.py`: `SMOKE_POOL_BUILD=1` builds the project's pool before the mission (with embeddings when `P2P_EMBED_MODEL` is set), waits up to 5 minutes, saves `context-pool.json` and checks the build. Each run's `INFO` line now counts `context.injected` events.
- Ollama keeps both models loaded when `OLLAMA_MAX_LOADED_MODELS` is 2 or more (the owner's PC has 6).

## 2a. Measured on the owner's PC (2026-11-15)

20 questions about this repo, each with a known right file, over 5.3 MB of code (2,119 chunks), with `qwen2.5-coder:7b` loaded on the same RX 7900 XT. Standalone mirror of the pool's method (BM25, cosine, reciprocal rank fusion), not the gateway code.

| Embedding model | VRAM | Index speed | Right file in top 5: keyword / embeddings / hybrid | Top 1: keyword / embeddings / hybrid | Per question |
| --- | --- | --- | --- | --- | --- |
| embeddinggemma (300M) | 0.49 GB | 4.84 MB/min (5.3 MB in 66 s) | 18 / 17 / 18 | 13 / 11 / 13 | 137 ms |
| qwen3-embedding:8b | 7.8 GB | 0.58 MB/min (8.4x slower) | 18 / 16 / 19 | 13 / 12 / 12 | 496 ms |

- Keyword search is already strong on this repo, because file names and comments are descriptive. Embeddings find different files: each method finds questions the other misses, so hybrid is never worse than keyword alone and the 8B model adds one more.
- For a default, the small model is the better trade: almost the same results at 8 times the speed and 1/16 of the memory. The 8B model fits the unified-memory profiles, where memory is plentiful and indexing runs once.
- At the small model's speed, indexing 100 MB takes about 21 minutes and 500 MB about 1.7 hours, once; later builds only embed changed files.
- Both models stayed loaded beside the coding model, the pattern the Halo notes describe.

## 3. How it is secure

- Off by default; earlier rounds stay comparable.
- Builds run as the project editor's key at its trust level; the embedding model must be one the key may use and the operator catalog allows (NIST AC-3).
- Hits enter the conversation as an untrusted tool result, never a system message (OWASP LLM01).
- The model tag is allow-listed in the harness (CWE-20) and by the node entrypoint; the build wait is bounded (CWE-400).
- Pool limits stay as they are (see Limitations).

## 4. How to use it

```bash
GATEWAY_CONTEXT_POOL=true P2P_EMBED_MODEL=embeddinggemma:latest SMOKE_POOL_BUILD=1 \
  docker compose -f deploy/compose.yml ... --profile autopilot run --rm autopilot-e2e
```

On a host Ollama, also list the embedding model in `P2P_HOST_OLLAMA_MODELS` (ollama-guard's allow-list), for example `qwen2.5-coder:7b,embeddinggemma:latest`. Use the tagged form: the node and gateway compare model names exactly.

## 5. Dependencies

No new dependencies.

## 6. Limitations and known risks

- **The standard pool is sized for projects up to tens of MB.** In the default `standard` preset one build embeds at most 5,000 chunks (about 24 MB of text at 4.8 KB a chunk), a project keeps at most 20,000 vectors, and the stored index file is capped at 32 MB. For 100 to 500 MB codebases set `GATEWAY_CONTEXT_POOL_SIZE=large` (120,000 chunks and vectors, 512 MiB of text, 3 h builds), which the unified-memory hardware profiles do; owner decision 2026-11-15 ([context-pool.md](context-pool.md#size-presets)). `large` has not yet been run on a real 100 to 500 MB repo.
- The quick eval tasks have 2 to 4 files each, so search cannot make them faster; a speed effect needs a large-repo task.
- The search query is the user's goal text; a vague goal gives weak hits.

## 7. Troubleshooting

- Gateway exits with "GATEWAY_CONTEXT_POOL_EMBED_MODEL needs GATEWAY_CONTEXT_POOL": set `GATEWAY_CONTEXT_POOL=true` or clear `P2P_EMBED_MODEL`.
- `embeddings stored for the pool` fails: the node does not serve the embedding model (check `P2P_HOST_OLLAMA_MODELS` and `ollama list`).

## 8. Test evidence

- [2026-11-15_140747Z_perf_d2491a3](../../HistoryTest/runs/2026-11-15_140747Z_perf_d2491a3/RUN.md): retrieval check on the PC, pass.
- [2026-11-15_153709Z_gateway_63a20e5](../../HistoryTest/runs/2026-11-15_153709Z_gateway_63a20e5/RUN.md): size presets (`GATEWAY_CONTEXT_POOL_SIZE`), Go suite and compose pass-through, pass.
- [2026-11-15_083046Z_deploy_0288398](../../HistoryTest/runs/2026-11-15_083046Z_deploy_0288398/RUN.md): compose interpolation with and without `P2P_EMBED_MODEL`, compose hardening 90 of 90, harness compile.
