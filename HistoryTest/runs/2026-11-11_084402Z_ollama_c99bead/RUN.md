# 2026-11-11_084402Z_ollama_c99bead — Diagnosis: is qwen2.5:14b kept loaded in the bundled Ollama under 16 GB

- **Date (UTC) / duration:** 2026-11-11T08:44:02Z / 1428.0 s
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** c99bead7e8b7ca76ec6139106cf97f61c9546739 / not recorded
- **Area / components under test:** ollama (manual test)
- **Machine:** user PC (Windows)

## What was tested and why

Repeat the bundled Ollama start, pull job and warm-up alone, and record ollama ps, server log, docker stats and OOM state, to find why the 14B model was missing in the fns run.

## How it was run

Windows PC, clone of c99bead, compose project o14, P2P_OLLAMA_MEM_GB=16, nothing else running in Docker.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs` on 2026-11-11T09:17:36Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

All three models loaded and stayed loaded (qwen2.5:14b 9.9 GB, llama3.2:1b 1.5 GB, nomic-embed-text 389 MB, 100% CPU) for 19 minutes; container 10.97 of 16 GiB; OOMKilled false, RestartCount 0; warm-up generate 200 in 19.6 s; no WARN or ERROR.

passed not counted, failed not counted, skipped not counted; duration 1428.0 s.

## Failures and analysis

Harness: the step `ollama run qwen2.5:14b hi` via docker compose exec -T hung on stdin and was killed after 20 min (o14-2-run.log empty); no request reached the server. Fault not reproduced.

## Verdict: pass

Diagnosis completed; the product behaved correctly.

## How to reproduce

Check out commit `c99bead7e8b7` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/o14/o14-1-serverlog.log`: log of the run
- `logs/o14/o14-2-ps.txt`: log of the run
- `logs/o14/o14-2-run.log`: log of the run
- `logs/o14/o14-3-stats.txt`: log of the run
- `logs/o14/o14-4-inspect.txt`: log of the run
- `logs/o14/o14-5-serverlog-after.log`: log of the run
- `logs/o14/o14-done.txt`: log of the run
- `logs/o14/o14-down.log`: log of the run
- `logs/o14/o14-ps-before.txt`: log of the run
- `logs/o14/o14-pull.log`: log of the run
- `logs/o14/o14-up.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_084402Z_ollama_c99bead`
