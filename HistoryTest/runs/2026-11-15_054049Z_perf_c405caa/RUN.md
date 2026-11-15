# 2026-11-15_054049Z_perf_c405caa — CPU bench round 3/3b: speculative decoding (llama.cpp, 0.5b draft) and host Ollama reachability

- **Date (UTC) / duration:** 2026-11-15T05:40:49Z / 2200.0 s
- **Requested by / task or thread:** Speed up CPU model and test runs
- **Commit / branch / PR:** c405caa4 / 487
- **Area / components under test:** perf (manual test)
- **Machine:** user PC (Windows)

## What was tested and why

Rank 5 of the CPU speed-up plan: does speculative decoding (qwen2.5-coder:0.5b drafting for the same qwen2.5-coder:7b GGUF, ID dae161e27b0e) speed up decode on the PC CPU, and are answers unchanged? Also rank 7 prerequisite: can a container reach a second native Ollama bound to 127.0.0.1:11600 through host.docker.internal?

## How it was run

llama.cpp server b11977 pinned by digest, Docker, --threads 12, ctx 8192, parallel 1, user 65534, cap-drop ALL, read-only; scripts/cpu_bench.py --api llamacpp --repeats 2 --gen 256 (7000-char prompt, temperature 0, seed 1). L0 no draft; L1 draft max 16; L2 draft max 8. Round 3 L1/L2 failed because b11977 removed --draft-max/--draft-min; round 3b re-ran them with --spec-type draft-simple --spec-draft-n-max/--spec-draft-n-min. RAM still at 2133 MT/s (before the BIOS change).

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Decode tok/s, cold calls (1840-token prompt, 256 generated): L0 5.56/5.54; L1 11.43/10.57 (about 2.0x, draft acceptance 54-59%); L2 10.44/11.36 (about 1.9x). Repeat-turn (prefix) call: L0 5.41, L1 17.51 (3.2x, 94% acceptance), L2 12.8. Wall per 256-token answer: 72 s -> 51-55 s. Prefill is 10-15% slower with a draft (70 -> 60-63 tok/s). Answer digests are NOT identical between L0 and L1/L2 for the same call position, so speculative decoding here changes some greedy outputs (numerics of batched verification); quality impact not measured. Host reachability: host.docker.internal:11600 -> version 0.40.16, rc 0.

passed 3, failed 0, skipped not counted; duration 2200.0 s.

## Failures and analysis

Round 3 L1/L2: llama-server refused --draft-max (argument removed in b11977); fixed in 3b. Answer digests differ, see results.

## Verdict: partial

No reason recorded.

## How to reproduce

Copy scripts/cpu_bench.py and the two artifacts to D:\p2p-ai-ci\bench on the PC with the bench-ollama-models volume holding both models; run run-cpu-bench3.ps1 then run-cpu-bench3b.ps1.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/cpu_bench.py`: other evidence
- `artifacts/run-cpu-bench3.ps1`: other evidence
- `artifacts/run-cpu-bench3b.ps1`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/cb3.log`: log of the run
- `logs/cb3b.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/cb3-results.jsonl`: result file
- `results/cb3b-results.jsonl`: result file
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 2 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_054049Z_perf_c405caa`
