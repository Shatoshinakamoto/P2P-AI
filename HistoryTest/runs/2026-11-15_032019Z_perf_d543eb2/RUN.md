# 2026-11-15_032019Z_perf_d543eb2 — CPU inference benchmark round 1 on the PC: qwen2.5-coder:7b in the eval Ollama image (baseline, flash attention + q8 KV,

- **Date (UTC) / duration:** 2026-11-15T03:20:19Z / 1460.0 s
- **Requested by / task or thread:** Speed up CPU model and test runs
- **Commit / branch / PR:** d543eb2 / claude/project-thread-bzpfed (test harness at d543eb2)
- **Area / components under test:** perf (other test)
- **Machine:** user PC (Windows)

## What was tested and why

Find where CPU time goes in Autopilot eval rounds and whether Ollama server settings make the eval model faster, before changing anything. Same model as rounds 7 and 8 (qwen2.5-coder:7b, ID dae161e27b0e), same image (p2p-ai/ollama:dev, Ollama 0.40.15).

## How it was run

scripts/cpu_bench.py (this branch) against one bench-ollama container per server setting, started by artifacts/run-cpu-bench1.ps1: port 127.0.0.1:11500, cap-drop ALL, no-new-privileges, read-only root, 24 GB memory. Prompt about 1,860 tokens ending in a whole-file rewrite request, 256 tokens generated, temperature 0, seed 1. A first attempt (logs/cb1-aborted-shortgen.log, pull progress lines removed) asked for a short answer, so the model stopped after 17 tokens; it was stopped and restarted with the whole-file task.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\bench on the test PC` on 2026-11-15T03:56:09Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Docker defaults: prefill 59.6 and 60.3 tok/s, decode 5.40 and 4.69 tok/s; prefix call (same conversation plus one turn) prefill 2,953 tok/s (cache reused), decode 3.8 tok/s. Flash attention + q8_0 KV: prefill 49.9, decode 4.6 (no gain). Two parallel slots, two calls at once: decode 2.73 + 4.29 tok/s, 418 tokens in 111.3 s wall. Thread and batch configurations did not run (PowerShell 5 stripped the quotes of the JSON options, exit 2), see round 2. Host Ollama was skipped because a model was loaded on it (the user's own server is not touched).

passed 7, failed 5, skipped not counted; duration 1460.0 s.

## Failures and analysis

Harness only: JSON quoting under PowerShell 5 (fixed in round 2 with key=value options). No product code under test.

## Verdict: partial

Baseline, flash attention and parallel slots measured; the thread and batch sweep did not run (redone in round 2).

## How to reproduce

On the PC: copy scripts/cpu_bench.py and artifacts/run-cpu-bench1.ps1 to D:\p2p-ai-ci\bench and run the script with PowerShell (about 25 minutes, needs Docker and the p2p-ai/ollama:dev image).

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/cpu_bench.py`: other evidence
- `artifacts/run-cpu-bench1.ps1`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/logs/cb1-aborted-shortgen.log`: log of the run
- `logs/logs/cb1.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/results/cb1-aborted-shortgen.jsonl`: result file
- `results/results/cb1-results.jsonl`: result file
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_032019Z_perf_d543eb2`
