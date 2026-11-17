# 2026-11-17_125010Z_sharded_620d6a9 — S2 prep: Vulkan build ctest after freeing the first stage pair before the tamper check (llvmpipe)

- **Date (UTC) / duration:** 2026-11-17T12:50:10Z / 50.0 s
- **Requested by / task or thread:** thread:split-models-gpu-S2-prep
- **Commit / branch / PR:** 620d6a9eb0f40bcd3630be8b526a7cbab975cc00 / 569
- **Area / components under test:** sharded (integration test)
- **Machine:** cloud container

## What was tested and why

Regression check of the test_sharded change made for the 32B PC run (the first head/tail pair is freed before the tamper check loads a second one).

## How it was run

Vulkan build as in run 2026-11-17_091053Z; GGML_VK_VISIBLE_DEVICES=0 P2PGPU_TEST_STAGE_BACKEND=vulkan; default split; ctest -j2.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 50.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

same env; ctest --test-dir build-vk

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/LastTest.log`: log of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_125010Z_sharded_620d6a9`
