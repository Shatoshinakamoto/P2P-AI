# 2026-11-23_052816Z_tandemforge-model-bench_71c73b3 — Model speed qwen2.5-coder:7b, round 2

- **Date (UTC) / duration:** 2026-11-23T05:28:16Z / 135.0 s
- **Requested by / task or thread:** finish-tf-ide-thread
- **Commit / branch / PR:** 71c73b3 / TandemForge#172
- **Area / components under test:** tandemforge-model-bench (other test)
- **Machine:** user PC (Windows)

## What was tested and why

Model-speed benchmark for docs/benchmarks.md (Phase-5 gate), prompt cache reuse prevented.

## How it was run

qwen2.5-coder:7b (same model as earlier rounds), Ollama 0.40.17 on 127.0.0.1:11434, num_ctx 8192, 128 tokens per answer; GPU set 3 runs + 4 at once; CPU set num_gpu=0, 2 runs. No other model loaded before or during (ollama-ps).

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:/p2p-ai-ci/tf-ws-out*` on 2026-11-23T06:54:37Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

RX 7900 XT: cold load 7.8 s, TTFT 0.07 s short / 0.74 s long (2264 tokens), prompt 3408 tok/s, generation 113.6 / 108.9 tok/s, 7445 MB VRAM; 4 at once 114.2 tok/s total. CPU-only Ryzen 9 5900X: cold load 4.7 s, TTFT 0.34 s / 24.3 s, prompt 93 tok/s, generation 9.3 / 8.2 tok/s, 7769 MB RAM.

passed not counted, failed not counted, skipped not counted; duration 135.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

complete, no interference

## How to reproduce

Clone TandemForge with core.autocrlf=false at the commit, py -3.14 -m venv, pip install -r requirements.txt and -e .[dev,ollama] in packages/python, run the command as an ordinary (non-admin) user.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/bench-cpu.md`: other evidence
- `artifacts/bench-gpu.md`: other evidence
- `artifacts/hardware.txt`: other evidence
- `artifacts/ollama-ps.txt`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/bench-cpu.log`: log of the run
- `logs/bench-gpu.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/bench-cpu.json`: result file
- `results/bench-gpu.json`: result file
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_052816Z_tandemforge-model-bench_71c73b3`
