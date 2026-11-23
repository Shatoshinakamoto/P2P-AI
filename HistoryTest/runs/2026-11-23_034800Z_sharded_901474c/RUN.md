# 2026-11-23_034800Z_sharded_901474c — PC S2: Qwen2.5-32B split 42:22 refused, RX 580 tail short of memory

- **Date (UTC) / duration:** 2026-11-23T03:48:00Z / not recorded
- **Requested by / task or thread:** thread: split models across machines with GPU backends (S2, S3 real MoE)
- **Commit / branch / PR:** 901474c0 / main
- **Area / components under test:** sharded (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

S2 of the plan: a 32B model too big for either card, split across the 7900 XT (head) and RX 580 (tail). This first split was the planned 42 of 64 layers on the head.

## How it was run

Maintainer PC (Windows, MSYS2 mingw64, GCC 16.2.0, CMake 4.4.5). git clone --depth 1 of main at 901474c0 into D:\p2p-ai-ci\s2\src; cmake -G Ninja -DCMAKE_BUILD_TYPE=Release -DP2PGPU_WITH_LLAMA=ON -DP2PGPU_LLAMA_VULKAN=ON -DP2PGPU_ENABLE_MTLS=OFF; build test_sharded test_inference infer_cli. Vulkan0 = AMD Radeon RX 7900 XT (19652 MiB free), Vulkan1 = AMD Radeon RX 580 2048SP (7402 MiB free). Tests: P2PGPU_TEST_STAGE_BACKEND=vulkan, P2PGPU_TEST_HEAD_GPU=0, P2PGPU_TEST_TAIL_GPU=1. Model bartowski Qwen2.5-32B-Instruct Q4_K_M rev 2116cbb3, 19,851,336,576 bytes, sha256 2e5f6dae...e519e. P2PGPU_TEST_SPLIT=42, P2PGPU_TEST_MAX_MODEL_GIB=24, P2PGPU_TEST_BASELINE=0. Log: logs\s2-step2.txt.

Only a written report of this run is available here: the raw logs are not in this folder.

Collected from `D:\p2p-ai-ci\logs` on 2026-11-23T03:59:32Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

The free-memory precheck refused the 22-layer tail before allocating anything, as designed (fail closed with the numbers). 123 passed, 1 failed, exit 1. Retried once with split 46 (next run).

passed 123, failed 1, skipped not counted.

## Failures and analysis

tail load: ResourceExhausted "stage needs about 7478 MiB on Vulkan1 but only 7402 MiB are free"; FAIL test_sharded.cpp:636 (head.ok() && tail.ok()).

## Verdict: fail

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

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_034800Z_sharded_901474c`
