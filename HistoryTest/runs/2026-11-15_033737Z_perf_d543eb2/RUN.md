# 2026-11-15_033737Z_perf_d543eb2 — CPU inference benchmark round 2 on the PC: thread and batch sweep in Docker, native Windows Ollama CPU-only

- **Date (UTC) / duration:** 2026-11-15T03:37:37Z / 1065.0 s
- **Requested by / task or thread:** Speed up CPU model and test runs
- **Commit / branch / PR:** d543eb2 / claude/project-thread-bzpfed (test harness at d543eb2)
- **Area / components under test:** perf (other test)
- **Machine:** user PC (Windows)

## What was tested and why

Second half of the CPU settings check: does the thread count, the prompt batch size or running Ollama natively on Windows (instead of in the Docker Desktop VM) make the eval model faster? Same model and image as round 1.

## How it was run

artifacts/run-cpu-bench2.ps1 with scripts/cpu_bench.py (sha256 28c6bbb4...): part A one bench-ollama container (as round 1) with num_thread 6, 8, 10, 12, 16, 20 and num_batch 1024 per request; part B a second native ollama.exe serve (0.40.16) on 127.0.0.1:11600 with the same model files, num_gpu=0 (CPU only), default and 8, 12, 16, 24 threads, stopped at the end. The user's own Ollama on 11434 was not used. 128 tokens generated per call, otherwise as round 1.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\bench on the test PC` on 2026-11-15T03:56:23Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Decode (writing) stayed between 4.67 and 5.76 tok/s in every configuration: Docker default 5.51, threads 6 to 20 4.67 to 5.67, batch 1024 5.62, native CPU 4.91 to 5.76. Prefill (reading) rose with threads: Docker 50 to 63 at 6 to 12 threads, 74 at 16, 83 at 20; native 101 at default threads, 105 to 117 at 12 to 24. Prefix calls reused the cache everywhere (1,778 to 4,467 tok/s). Conclusion: decode is bound by memory bandwidth (4.7 GB per token at about 5 tok/s is about 24 GB/s); native Windows with all threads reads prompts up to 1.9 times faster than the eval defaults.

passed 12, failed 0, skipped not counted; duration 1065.0 s.

## Failures and analysis

None.

## Verdict: pass

All 12 configurations ran and returned counters (exit 0 each).

## How to reproduce

On the PC: copy scripts/cpu_bench.py and artifacts/run-cpu-bench2.ps1 to D:\p2p-ai-ci\bench, keep the Docker volume bench-ollama-models from round 1 (or pull qwen2.5-coder:7b into it), run the script with PowerShell (about 18 minutes).

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/cpu_bench.py`: other evidence
- `artifacts/run-cpu-bench2.ps1`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/logs/cb2.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/results/cb2-results.jsonl`: result file
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_033737Z_perf_d543eb2`
