# 2026-11-23_035000Z_sharded_901474c — PC S2: Qwen2.5-32B split 46:18 across RX 7900 XT and RX 580 (Vulkan), 4.92 tokens/s

- **Date (UTC) / duration:** 2026-11-23T03:50:00Z / not recorded
- **Requested by / task or thread:** thread: split models across machines with GPU backends (S2, S3 real MoE)
- **Commit / branch / PR:** 901474c0 / main
- **Area / components under test:** sharded (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

S2 of the plan: a 32B model that fits on neither card alone runs as two stages, one per GPU, in one PC (single host; the two-machine run S4 is deferred).

## How it was run

Maintainer PC (Windows, MSYS2 mingw64, GCC 16.2.0, CMake 4.4.5). git clone --depth 1 of main at 901474c0 into D:\p2p-ai-ci\s2\src; cmake -G Ninja -DCMAKE_BUILD_TYPE=Release -DP2PGPU_WITH_LLAMA=ON -DP2PGPU_LLAMA_VULKAN=ON -DP2PGPU_ENABLE_MTLS=OFF; build test_sharded test_inference infer_cli. Vulkan0 = AMD Radeon RX 7900 XT (19652 MiB free), Vulkan1 = AMD Radeon RX 580 2048SP (7402 MiB free). Tests: P2PGPU_TEST_STAGE_BACKEND=vulkan, P2PGPU_TEST_HEAD_GPU=0, P2PGPU_TEST_TAIL_GPU=1. Same 32B model and sha256. P2PGPU_TEST_SPLIT=46, P2PGPU_TEST_MAX_MODEL_GIB=24, P2PGPU_TEST_BASELINE=0 (32B CPU baseline too slow), so the text is checked for being non-empty and the same on both runs. Log: logs\s2-step2b.txt.

Only a written report of this run is available here: the raw logs are not in this folder.

Collected from `D:\p2p-ai-ci\logs` on 2026-11-23T03:59:32Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Split output " Paris. Correct! The capital of France is indeed Paris." (12 tokens, 12 round-trips). Node A (Vulkan0, layers 0-45) 13,814,423,552 weight bytes, node B (Vulkan1, layers 46-63) 6,030,934,016, 0 bytes in host memory on either. 12 tokens in 2.44 s (4.92 tokens/s, includes prefill). test_sharded 137 passed, 0 failed, exit 0. Not compared with a single-node baseline (skipped).

passed 137, failed 0, skipped not counted.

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

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_035000Z_sharded_901474c`
