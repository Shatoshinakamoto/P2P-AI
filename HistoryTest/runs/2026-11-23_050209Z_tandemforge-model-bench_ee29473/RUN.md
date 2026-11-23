# 2026-11-23_050209Z_tandemforge-model-bench_ee29473 — Model speed qwen2.5-coder:7b, round 1

- **Date (UTC) / duration:** 2026-11-23T05:02:09Z / 142.0 s
- **Requested by / task or thread:** finish-tf-ide-thread
- **Commit / branch / PR:** ee29473 / TandemForge#172
- **Area / components under test:** tandemforge-model-bench (other test)
- **Machine:** user PC (Windows)

## What was tested and why

Model-speed benchmark (GPU and CPU-only) with scripts/model_bench.py.

## How it was run

qwen2.5-coder:7b on Ollama 0.40.17, num_ctx 8192, 128 tokens per answer

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:/p2p-ai-ci/tf-ws-out*` on 2026-11-23T06:54:36Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

GPU 106 tok/s, CPU 6.8 tok/s generation; long-prompt prompt speed 158712 (GPU) and 6794 (CPU) tokens/s.

passed not counted, failed not counted, skipped not counted; duration 142.0 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: invalid

Invalid: identical prompts let Ollama reuse its prompt cache, so long-prompt speed and TTFT measured the cache. Fixed in 71c73b3 (one unique first line per request); see the round-2 run.

## How to reproduce

Clone TandemForge with core.autocrlf=false at the commit, py -3.14 -m venv, pip install -r requirements.txt and -e .[dev,ollama] in packages/python, run the command as an ordinary (non-admin) user.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/ollama-ps.txt`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/bench-cpu.log`: log of the run
- `logs/bench-gpu.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/bench-cpu.json`: result file
- `results/bench-gpu.json`: result file
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_050209Z_tandemforge-model-bench_ee29473`
