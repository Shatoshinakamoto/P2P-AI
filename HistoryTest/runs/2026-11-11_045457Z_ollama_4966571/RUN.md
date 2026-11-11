# 2026-11-11_045457Z_ollama_4966571 — Bundled Docker Ollama stack with model pull job and preload image (first try)

- **Date (UTC) / duration:** 2026-11-11T04:54:57Z / 1023.0 s
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** 4966571ffec43debcc279832df39a5eaa987299f / not recorded
- **Area / components under test:** ollama (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

Stack with the bundled Ollama (deploy/compose.ollama.yml) instead of host Ollama: one-shot pull job, warm-up, toolkits e2e with a real model, and the preload image build.

## How it was run

Windows PC, Docker Desktop, bundle ol-full.bundle. compose up ollama, --profile init run ollama-pull, compose up --profile sandbox, toolkits-e2e; preload image build and ollama list in it.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs` on 2026-11-11T09:17:36Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

24/25 checks passed. Preload build succeeded; the first preload list printed nothing because no ollama server was started in the container (harness fault, fixed in the next run).

passed 24, failed 1, skipped not counted; duration 1023.0 s.

## Failures and analysis

'the gateway sees the model qwen2.5:14b' failed: the node reported only nomic-embed-text. Cause not found in this run; see the later diagnosis run (o14).

## Verdict: partial

One model-visibility check failed.

## How to reproduce

Check out commit `4966571ffec4` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/olk/olk-clone.log`: log of the run
- `logs/olk/olk-done.txt`: log of the run
- `logs/olk/olk-e2e.log`: log of the run
- `logs/olk/olk-env.log`: log of the run
- `logs/olk/olk-ollama-up.log`: log of the run
- `logs/olk/olk-preload-build.log`: log of the run
- `logs/olk/olk-preload-list.log`: log of the run
- `logs/olk/olk-preload-list2.log`: log of the run
- `logs/olk/olk-pull.log`: log of the run
- `logs/olk/olk-sha.txt`: log of the run
- `logs/olk/olk-stack.log`: log of the run
- `logs/olk/olk-up.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_045457Z_ollama_4966571`
