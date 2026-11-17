# 2026-11-17_090832Z_sharded_b2cf6ca — S1: C++ runtime ctest, Vulkan build, both stages on Vulkan (Mesa llvmpipe software driver)

- **Date (UTC) / duration:** 2026-11-17T09:08:32Z / 52.6 s
- **Requested by / task or thread:** thread:split-models-gpu-S1
- **Commit / branch / PR:** b2cf6ca3a15e52541c03061df5ecca895575820f / claude/project-thread-6ls8ie
- **Area / components under test:** sharded (integration test)
- **Machine:** cloud container

## What was tested and why

First run of the stage executor on a Vulkan device: real Qwen2.5-0.5B, head and tail stages each on Vulkan0, output compared with single-node llama.cpp on the CPU. Plus every other ctest suite in the Vulkan build.

## How it was run

Build: -DP2PGPU_WITH_LLAMA=ON -DP2PGPU_LLAMA_VULKAN=ON with Ubuntu libvulkan-dev 1.3.275, glslc (shaderc 2023.8) and mesa-vulkan-drivers (llvmpipe, LLVM 20.1.2). GGML_VK_VISIBLE_DEVICES=0 because ggml skips CPU-type Vulkan devices by default; P2PGPU_TEST_STAGE_BACKEND=vulkan. Same model and pins as the CPU run.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 0, failed 1, skipped 0 (packages); exit code 8; duration 52.6 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 8.

## How to reproduce

cmake ... -DP2PGPU_WITH_LLAMA=ON -DP2PGPU_LLAMA_VULKAN=ON; GGML_VK_VISIBLE_DEVICES=0 P2PGPU_TEST_STAGE_BACKEND=vulkan P2PGPU_TEST_MODEL=<gguf> P2PGPU_TEST_MODEL_SHA256=... ctest --test-dir build-vk

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/LastTest.log`: log of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_090832Z_sharded_b2cf6ca`
