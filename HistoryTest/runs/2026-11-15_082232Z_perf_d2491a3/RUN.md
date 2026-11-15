# 2026-11-15_082232Z_perf_d2491a3 — MoE experiment qwen3-coder:30b on RX 7900 XT (step 3, labeled, not an eval-model run)

- **Date (UTC) / duration:** 2026-11-15T08:22:32Z / 321.0 s
- **Requested by / task or thread:** Optimize GPU model and test runs
- **Commit / branch / PR:** d2491a3 / claude/project-thread-ljozz5
- **Area / components under test:** perf (other test)
- **Machine:** user PC (Windows)

## What was tested and why

Separate experiment: does the 30B-A3B MoE coding model fit and run on the 20 GB card, and does q8_0 KV make the difference.

## How it was run

gpu-bench.ps1 -Step moe: sets moe-fa-q8 (flash attention on, q8_0) and moe-default (auto, f16), prompts about 7.2K and 14.5K tokens, num_ctx 10240/20480.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\gpu\out\20261115_082232-moe` on 2026-11-15T08:30:28Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

q8_0: fully in VRAM (19.6 GB), prompt reading 2,020 tok/s at 14.5K. f16: 20.3 GB, 20.1 GB on GPU (spills), prompt reading 228 tok/s at 14.5K. Write speed not measurable: the model answered in 13 to 18 tokens.

passed not counted, failed not counted, skipped not counted; duration 321.0 s.

## Failures and analysis

moe-default set invalid: the owner's own Ollama loaded qwen2.5-coder:7b on the same GPU during it (bench WARN at 08:25:12Z and 08:27:50Z). Write-speed numbers of both sets not reliable (too few tokens).

## Verdict: partial

No reason recorded.

## How to reproduce

Check out commit `d2491a3` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/step3/bench.log`: log of the run
- `logs/step3/ps.jsonl`: log of the run
- `logs/step3/results.jsonl`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_082232Z_perf_d2491a3`
