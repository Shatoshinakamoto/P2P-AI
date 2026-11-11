# 2026-11-11_054726Z_ollama_c99bead — Bundled Docker Ollama stack, 16 GB limit, preload image and guard deny

- **Date (UTC) / duration:** 2026-11-11T05:47:26Z / 426.0 s
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** c99bead7e8b7ca76ec6139106cf97f61c9546739 / not recorded
- **Area / components under test:** ollama (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

Bundled Ollama stack after the fixes (warm every pulled model, PR #267), toolkits e2e with a real model, preload image with a running server, and the guard refusing pull/delete.

## How it was run

Windows PC, bundle fn-full.bundle, P2P_OLLAMA_MEM_GB=16. guard-deny.py mounted into a container for the 403 probe.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs` on 2026-11-11T09:17:36Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

25/26 checks passed. Preload list shows the models. Guard: pull 403, delete 403; host tags unchanged.

passed 25, failed 1, skipped not counted; duration 426.0 s.

## Failures and analysis

'the gateway sees the model qwen2.5:14b' failed: only llama3.2:1b and nomic-embed-text were loaded after the pull job. A later diagnosis (o14) did not reproduce it with the same commit and limit; likely memory pressure from a concurrent Docker run.

## Verdict: partial

One model-visibility check failed.

## How to reproduce

Check out commit `c99bead7e8b7` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/fns/fns-clone.log`: log of the run
- `logs/fns/fns-deny.log`: log of the run
- `logs/fns/fns-done.txt`: log of the run
- `logs/fns/fns-e2e.log`: log of the run
- `logs/fns/fns-env.log`: log of the run
- `logs/fns/fns-ho-up.log`: log of the run
- `logs/fns/fns-ollama-up.log`: log of the run
- `logs/fns/fns-preload-build.log`: log of the run
- `logs/fns/fns-preload-list.log`: log of the run
- `logs/fns/fns-ps.txt`: log of the run
- `logs/fns/fns-pull.log`: log of the run
- `logs/fns/fns-sha.txt`: log of the run
- `logs/fns/fns-stack.log`: log of the run
- `logs/fns/fns-tags-after.json`: log of the run
- `logs/fns/fns-tags-before.json`: log of the run
- `logs/fns/fns-up.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 3 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_054726Z_ollama_c99bead`
