# 2026-11-15_153703Z_volunteer_7cb7e3c — Hardware profile on the PC's own Ollama after the rs3 fixes (rs4)

- **Date (UTC) / duration:** 2026-11-15T15:37:03Z / 160.0 s
- **Requested by / task or thread:** restructure thread
- **Commit / branch / PR:** 7cb7e3c5 / 493
- **Area / components under test:** volunteer (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

Rerun of rs3 with the three fixes: the Windows restart rereads OLLAMA_* from the machine and user settings, the Go node auto-loads every allowed installed model with an /api/embed fallback, and the all-addresses warning reads netstat on Windows.

## How it was run

rs4-apply.sh (rs3 steps without the pull, embeddinggemma already present; also KEEP_ALIVE and MAX_LOADED_MODELS from Ollama's server config, and /api/ps after the embed check). Source rs4-src-7cb7e3c5.tar.gz, SHA-256 checked with certutil.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Fixed: after apply Ollama's server config showed FLASH_ATTENTION true, KV_CACHE_TYPE q8_0, NUM_PARALLEL 2 with KEEP_ALIVE 15m and MAX_LOADED_MODELS 6 kept; after restore NUM_PARALLEL 6, flash attention off, KEEP_ALIVE 15m, MAX_LOADED_MODELS 6, saved file removed (the owner's settings exactly as before). The all-addresses warning now shows on Windows. Stack check 4 of 4. Still failing: embeddings 503 no_capacity 6 times; /api/ps listed only qwen2.5-coder:7b.

passed 7, failed 1, skipped not counted; duration 160.0 s.

## Failures and analysis

setup wrote the embedding model as 'embeddinggemma' while Ollama lists it as 'embeddinggemma:latest'; the node compares names exactly, so the allowed name never matched an installed one and AutoLoad skipped it. Fixed in ec2609ce: setup writes every model name with its tag (no tag = :latest).

## Verdict: partial

No reason recorded.

## How to reproduce

Extract rs4-src-7cb7e3c5.tar.gz to D:\p2p-ai-ci\rs4 and run 'C:\Program Files\Git\bin\bash.exe' D:/p2p-ai-ci/rs4-apply.sh.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/rs4-apply.sh`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/rs4-apply.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_153703Z_volunteer_7cb7e3c`
