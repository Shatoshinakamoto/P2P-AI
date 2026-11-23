# 2026-11-23_035300Z_sharded_901474c — PC S3: real qwen3-coder:30b MoE split 36:12 on RX 7900 XT + RX 580 equals single-node llama.cpp

- **Date (UTC) / duration:** 2026-11-23T03:53:00Z / not recorded
- **Requested by / task or thread:** thread: split models across machines with GPU backends (S2, S3 real MoE)
- **Commit / branch / PR:** 901474c0 / main
- **Area / components under test:** sharded (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

Real Qwen3 MoE model (qwen3moe, 48 layers) through the stage runtime on two GPUs, checked token by token against single-node llama.cpp on the CPU. Closes the TODO about the Q8_0 drift seen on the random fixtures.

## How it was run

Maintainer PC (Windows, MSYS2 mingw64, GCC 16.2.0, CMake 4.4.5). git clone --depth 1 of main at 901474c0 into D:\p2p-ai-ci\s2\src; cmake -G Ninja -DCMAKE_BUILD_TYPE=Release -DP2PGPU_WITH_LLAMA=ON -DP2PGPU_LLAMA_VULKAN=ON -DP2PGPU_ENABLE_MTLS=OFF; build test_sharded test_inference infer_cli. Vulkan0 = AMD Radeon RX 7900 XT (19652 MiB free), Vulkan1 = AMD Radeon RX 580 2048SP (7402 MiB free). Tests: P2PGPU_TEST_STAGE_BACKEND=vulkan, P2PGPU_TEST_HEAD_GPU=0, P2PGPU_TEST_TAIL_GPU=1. Model: Ollama blob of qwen3-coder:30b used in place, sha256-1194192c...3006a, 18,556,688,736 bytes (checked with certutil). P2PGPU_TEST_SPLIT=36, P2PGPU_TEST_MAX_MODEL_GIB=24, CPU baseline on. Log: logs\s2-step3.txt.

Only a written report of this run is available here: the raw logs are not in this folder.

Collected from `D:\p2p-ai-ci\logs` on 2026-11-23T03:59:32Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Baseline " Paris. The capital of Belgium is Brussels. What is the" (12 tokens); the split gives the identical 12 tokens (12 round-trips). Node A (Vulkan0, layers 0-35) 13,660,999,680 weight bytes, node B (Vulkan1, layers 36-47) 4,889,716,736, 0 in host memory (all expert stacks on the GPUs). 12 tokens in 3.16 s (3.80 tokens/s, includes prefill). test_sharded 140 passed, 0 failed, exit 0.

passed 140, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Check out commit `901474c0` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_035300Z_sharded_901474c`
