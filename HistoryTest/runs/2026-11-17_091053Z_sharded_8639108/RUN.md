# 2026-11-17_091053Z_sharded_8639108 — S1 re-run: C++ runtime ctest, Vulkan build, both stages on Vulkan (llvmpipe software driver), plus whole-model Vulkan sm

- **Date (UTC) / duration:** 2026-11-17T09:10:53Z / 63.4 s
- **Requested by / task or thread:** thread:split-models-gpu-S1
- **Commit / branch / PR:** 86391084e625b5b4e3fba7efd3d7f0e2a5c68085 / claude/project-thread-6ls8ie
- **Area / components under test:** sharded (integration test)
- **Machine:** cloud container

## What was tested and why

Re-run of 2026-11-17_090832Z after the test_inference fix: every ctest suite in the Vulkan build with both stages of the real Qwen2.5-0.5B on Vulkan0, plus test_inference --gpu-smoke vulkan (whole-model engine on Vulkan).

## How it was run

Build -DP2PGPU_WITH_LLAMA=ON -DP2PGPU_LLAMA_VULKAN=ON (libvulkan-dev 1.3.275, glslc shaderc 2023.8, mesa-vulkan-drivers llvmpipe LLVM 20.1.2). GGML_VK_VISIBLE_DEVICES=0 (ggml skips CPU-type Vulkan devices by default), P2PGPU_TEST_STAGE_BACKEND=vulkan.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 63.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

GGML_VK_VISIBLE_DEVICES=0 P2PGPU_TEST_STAGE_BACKEND=vulkan P2PGPU_TEST_MODEL=<gguf> P2PGPU_TEST_MODEL_SHA256=... ctest --test-dir build-vk && build-vk/test_inference --gpu-smoke vulkan

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/LastTest.log`: log of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_091053Z_sharded_8639108`
