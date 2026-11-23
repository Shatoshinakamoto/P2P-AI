# 2026-11-23_073500Z_split-helper_ad50b30 — Maintainer PC, Docker Desktop + both GPUs: desktop split helper path, 0.5B and 32B, 6/6 each

- **Date (UTC) / duration:** 2026-11-23T07:35:00Z / not recorded
- **Requested by / task or thread:** split sessions S5 thread
- **Commit / branch / PR:** ad50b30f / claude/project-thread-6ls8ie
- **Area / components under test:** split-helper (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

The whole desktop-app path on Windows: setup.sh --split-model with compose.split.yml in Docker Desktop, p2psplit run starting the native Vulkan stages, requests through the containerised gateway. Also the ctest wording fix.

## How it was run

Remote session on the maintainer PC at ad50b30f, in an untracked test copy of deploy/volunteer with a split-bin folder (p2psplit, p2pshard, stage programs, MinGW DLLs). Separate compose project and image tags so the real stack was untouched. Head RX 7900 XT (Vulkan0), tail RX 580 (Vulkan1).

Only a written report of this run is available here: the raw logs are not in this folder.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

ctest pubkey 1/1. 0.5B: setup exit 0, isolation probe 20/0, auto split 17:24, helper e2e 6/6, ready 3.5 s, answers 6.6 s and 2.1 s ('Paris, the capital of France, is a city located in'). 32B Q4_K_M: setup --force exit 0, auto split 45:64, tail 6013 MiB weights + 608 MiB KV on Vulkan1, helper e2e 6/6, ready 66.6 s, answers 64.7 s and 64.4 s for 7 tokens ('The capital of France is Paris.'); decode about 3 tok/s, about 61 s per answer is the head reloading 45 layers (known limitation). Stack down afterwards, no helper processes left.

passed 33, failed 0, skipped not counted.

## Failures and analysis

None. The first 32B setup stopped with exit 2 because .env existed: the intended guard; re-run with --force on the test copy. Observation: pipelines.json lists device_index 0 for both stages; that is by design (each stage process sees one GPU), now explained in efcfd3d9.

## Verdict: pass

All checks passed on real hardware for both models.

## How to reproduce

docs/commands/split-helper-e2e.md, compose mode, after setup.sh --split-model in a volunteer folder with split-bin

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_073500Z_split-helper_ad50b30`
