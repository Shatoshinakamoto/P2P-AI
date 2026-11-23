# 2026-11-23_033300Z_sharded_901474c — PC Vulkan build of the stage runtime (7900 XT + RX 580) and test_inference

- **Date (UTC) / duration:** 2026-11-23T03:33:00Z / not recorded
- **Requested by / task or thread:** thread: split models across machines with GPU backends (S2, S3 real MoE)
- **Commit / branch / PR:** 901474c0 / main
- **Area / components under test:** sharded (build test)
- **Machine:** user PC (Windows)

## What was tested and why

Builds the C++ stage runtime with the Vulkan backend on the PC that has the two AMD GPUs, as the base for the S2 and real-MoE runs, and runs test_inference.

## How it was run

Maintainer PC (Windows, MSYS2 mingw64, GCC 16.2.0, CMake 4.4.5). git clone --depth 1 of main at 901474c0 into D:\p2p-ai-ci\s2\src; cmake -G Ninja -DCMAKE_BUILD_TYPE=Release -DP2PGPU_WITH_LLAMA=ON -DP2PGPU_LLAMA_VULKAN=ON -DP2PGPU_ENABLE_MTLS=OFF; build test_sharded test_inference infer_cli. Vulkan0 = AMD Radeon RX 7900 XT (19652 MiB free), Vulkan1 = AMD Radeon RX 580 2048SP (7402 MiB free). Tests: P2PGPU_TEST_STAGE_BACKEND=vulkan, P2PGPU_TEST_HEAD_GPU=0, P2PGPU_TEST_TAIL_GPU=1. Log: logs\s2-build.txt; test_inference: logs\s2-step4-test_inference.txt.

Only a written report of this run is available here: the raw logs are not in this folder.

Collected from `D:\p2p-ai-ci\logs` on 2026-11-23T03:59:32Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

configure, build and infer_cli --list all exit 0; infer_cli lists cpu=1 vulkan=1 and both GPUs. test_inference (no model env): 54 passed, 0 failed, real-model smoke skipped. Five earlier build attempts are kept on the PC (s2-build-attempt1..5.txt): missing SPIRV-Headers (mingw-w64-x86_64-spirv-headers added to the package list), then three launcher problems (MSYS nice dropped TMP; a cmd start launcher hung; a PowerShell argument bug). None were code problems.

passed 54, failed 0, skipped not counted.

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

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_033300Z_sharded_901474c`
