# 2026-11-17_132529Z_sharded_8bd0142 — S3b Qwen3 MoE stages, Vulkan (llvmpipe): split vs llama.cpp on Qwen3 dense and tiny qwen3moe

- **Date (UTC) / duration:** 2026-11-17T13:25:29Z / 203.0 s
- **Requested by / task or thread:** thread: split models across machines with GPU backends (S3b)
- **Commit / branch / PR:** 8bd01424804ebb9e757b35d6cefbd39166e75713 (plus uncommitted changes) / claude/project-thread-6ls8ie
- **Area / components under test:** sharded (integration test)
- **Machine:** cloud container

## What was tested and why

Checks the qwen3moe forward pass with both stages on the Vulkan backend (expert stacks on the device via mul_mat_id), against single-node llama.cpp.

## How it was run

Cloud container, Vulkan build (P2PGPU_LLAMA_VULKAN=ON) on Mesa llvmpipe with GGML_VK_VISIBLE_DEVICES=0 (test only). s3brun.sh vulkan: regenerates the fixtures (same sha256), then test_sharded with P2PGPU_TEST_STAGE_BACKEND=vulkan on Qwen3-0.6B-Q8_0 and each tiny qwen3moe fixture.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 0, failed 2, skipped 0 (packages); exit code 1; duration 203.0 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 1.

## How to reproduce

Check out commit `8bd01424804e` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/make_tiny_qwen3moe.py`: test project as it was given to the test
- `projects/input/s3brun.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_132529Z_sharded_8bd0142`
