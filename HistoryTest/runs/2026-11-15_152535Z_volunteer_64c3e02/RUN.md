# 2026-11-15_152535Z_volunteer_64c3e02 — Hardware profile on the PC's own Ollama: --apply-ollama-settings and the embedding model (rs3)

- **Date (UTC) / duration:** 2026-11-15T15:25:35Z / 180.0 s
- **Requested by / task or thread:** restructure thread
- **Commit / branch / PR:** 64c3e02a / 493
- **Area / components under test:** volunteer (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

First run of --apply-ollama-settings against the volunteer's real host Ollama (Windows, Ollama 0.40.16, RX 7900 XT) and of the gpu-large embedding model through the own gateway. The owner approved the test (set 3 settings, restart once while idle, put the old values back, pull embeddinggemma).

## How it was run

rs3-apply.sh in Git Bash on the PC: record state; pull embeddinggemma; setup.sh --force --apply-ollama-settings (auto profile); read user/machine settings and Ollama's server config line; volunteer_stack_check.py; rs3_embed.py (embeddings through the gateway); compose down; unload; setup --force --no-start without the option (restore); record state again.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Setup picked gpu-large and wrote the user settings and the saved file; the stack check passed 4 of 4 with context_length 16384. Restore put the user settings back and removed the saved file. But Ollama's server config after the restart showed NUM_PARALLEL 1 and flash attention off, and after the restore NUM_PARALLEL 1 instead of the machine-wide 6. The embeddings call answered 503 no_capacity 5 times and 502 once; the node advertised only qwen2.5-coder:7b.

passed 4, failed 3, skipped not counted; duration 180.0 s.

## Failures and analysis

1) restart_host_ollama: Start-Process inherited setup's stale environment, so the new user values never reached Ollama and the machine-wide OLLAMA_* values were lost too. 2) Go node AutoLoad loads only one model, and Load uses /api/generate, which embedding-only models refuse with 400, so embeddinggemma was never loaded or advertised. 3) The all-addresses warning uses ss, missing on Windows, so the PC's Ollama on 0.0.0.0 was not reported. After the run the owner's Ollama was restarted by hand with an environment read from the registry; its server config again showed NUM_PARALLEL 6, KEEP_ALIVE 15m, MAX_LOADED_MODELS 6.

## Verdict: fail

No reason recorded.

## How to reproduce

Extract rs2-src-64c3e02a.tar.gz to D:\p2p-ai-ci\rs2 and run 'C:\Program Files\Git\bin\bash.exe' D:/p2p-ai-ci/rs3-apply.sh on a Windows PC with Docker Desktop and a host Ollama.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/rs3-apply.sh`: other evidence
- `artifacts/rs3_embed.py`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/rs3-apply.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_152535Z_volunteer_64c3e02`
