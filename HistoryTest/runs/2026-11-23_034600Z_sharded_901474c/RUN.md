# 2026-11-23_034600Z_sharded_901474c — PC smoke: Qwen2.5-0.5B split 12:12, head on RX 7900 XT, tail on RX 580 (Vulkan)

- **Date (UTC) / duration:** 2026-11-23T03:46:00Z / not recorded
- **Requested by / task or thread:** thread: split models across machines with GPU backends (S2, S3 real MoE)
- **Commit / branch / PR:** 901474c0 / main
- **Area / components under test:** sharded (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

First run of the GPU stages on real GPUs: one stage per card, checked token by token against single-node llama.cpp on the CPU.

## How it was run

Maintainer PC (Windows, MSYS2 mingw64, GCC 16.2.0, CMake 4.4.5). git clone --depth 1 of main at 901474c0 into D:\p2p-ai-ci\s2\src; cmake -G Ninja -DCMAKE_BUILD_TYPE=Release -DP2PGPU_WITH_LLAMA=ON -DP2PGPU_LLAMA_VULKAN=ON -DP2PGPU_ENABLE_MTLS=OFF; build test_sharded test_inference infer_cli. Vulkan0 = AMD Radeon RX 7900 XT (19652 MiB free), Vulkan1 = AMD Radeon RX 580 2048SP (7402 MiB free). Tests: P2PGPU_TEST_STAGE_BACKEND=vulkan, P2PGPU_TEST_HEAD_GPU=0, P2PGPU_TEST_TAIL_GPU=1. Model qwen2.5-0.5b-instruct-q4_0.gguf sha256 7671c0c3...af6ed, P2PGPU_TEST_SPLIT=12, CPU baseline on. Log: logs\s2-step1.txt.

Only a written report of this run is available here: the raw logs are not in this folder.

Collected from `D:\p2p-ai-ci\logs` on 2026-11-23T03:59:32Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Baseline " Paris, and it is the capital of Europe. It is" (12 tokens); the split gives the same 12 tokens (12 activation round-trips). Head Vulkan0 0 of 177355776 weight bytes in host memory, tail Vulkan1 0 of 245426688. 12 tokens in 6.02 s (1.99 tokens/s, includes prefill). test_sharded 139 passed, 0 failed, exit 0.

passed 139, failed 0, skipped not counted.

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

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_034600Z_sharded_901474c`
