# 2026-11-17_125859Z_sharded_9ff9c55 — S3a: Qwen3 dense split, Vulkan build, both stages on Vulkan (llvmpipe), plus full ctest with Qwen2

- **Date (UTC) / duration:** 2026-11-17T12:58:59Z / 108.7 s
- **Requested by / task or thread:** thread:split-models-gpu-S3a
- **Commit / branch / PR:** 9ff9c55c872079431272f4cc52e7c8f2fa59f0d9 / 569
- **Area / components under test:** sharded (integration test)
- **Machine:** cloud container

## What was tested and why

Qwen3-0.6B split 14:14 with both stages on Vulkan0, compared with single-node llama.cpp on the CPU; plus every ctest suite in the Vulkan build with Qwen2.5-0.5B on Vulkan stages.

## How it was run

Vulkan build as in run 2026-11-17_091053Z; GGML_VK_VISIBLE_DEVICES=0 P2PGPU_TEST_STAGE_BACKEND=vulkan; same models and script as the CPU S3a run.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 108.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

GGML_VK_VISIBLE_DEVICES=0 P2PGPU_TEST_STAGE_BACKEND=vulkan bash s3run.sh <build-vk>

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/s3run.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_125859Z_sharded_9ff9c55`
