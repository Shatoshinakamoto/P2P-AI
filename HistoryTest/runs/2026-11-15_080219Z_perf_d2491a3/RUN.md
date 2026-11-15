# 2026-11-15_080219Z_perf_d2491a3 — GPU settings bench, qwen2.5-coder:7b on RX 7900 XT (step 1)

- **Date (UTC) / duration:** 2026-11-15T08:02:19Z / 471.0 s
- **Requested by / task or thread:** Optimize GPU model and test runs
- **Commit / branch / PR:** d2491a3 / claude/project-thread-ljozz5
- **Area / components under test:** perf (other test)
- **Machine:** user PC (Windows)

## What was tested and why

Which Ollama settings make the eval model fastest on the PC GPU: flash attention auto vs on, f16 vs q8_0 KV cache, 1 vs 4 tasks at once, at prompts of about 3.7K, 14.5K and 28.4K tokens. Same model as every eval round (qwen2.5-coder:7b, ID dae161e27b0e).

## How it was run

gpu-bench.ps1 -Step settings starts a second Ollama 0.40.16 on 127.0.0.1:11600 per settings set (user's Ollama untouched) and runs cpu_bench.py (PR 487) with --gen 256 --repeats 2 and num_ctx 8192/20480/36864.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\gpu\out\20261115_080219-settings` on 2026-11-15T08:30:27Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Write speed 106.5/91.7/76.6 tok/s at 3.7K/14.5K/28.4K (defaults). Flash attention forced on: same as auto. q8_0 KV: 102.3/88.2/74.2 (-3 to -4%). 4 at once: 1.6x aggregate at 3.7K, about none at 14.5K and 28.4K. Prompt reading 2,300 to 3,400 tok/s. Model fully in VRAM in every set. No interference warnings.

passed not counted, failed not counted, skipped not counted; duration 471.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Check out commit `d2491a3` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/step1/bench.log`: log of the run
- `logs/step1/cpu_bench.py`: log of the run
- `logs/step1/gpu-bench.ps1`: log of the run
- `logs/step1/ps.jsonl`: log of the run
- `logs/step1/results.jsonl`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_080219Z_perf_d2491a3`
