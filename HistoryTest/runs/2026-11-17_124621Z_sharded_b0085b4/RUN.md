# 2026-11-17_124621Z_sharded_b0085b4 — S2 prep: Vulkan build ctest with an unequal split (16:8) and the new test knobs (llvmpipe)

- **Date (UTC) / duration:** 2026-11-17T12:46:21Z / 50.8 s
- **Requested by / task or thread:** thread:split-models-gpu-S2-prep
- **Commit / branch / PR:** b0085b4fc675e113928dfe26000d4087ed1a24bb / 569
- **Area / components under test:** sharded (integration test)
- **Machine:** cloud container

## What was tested and why

Checks the knobs added for the PC run (P2PGPU_TEST_SPLIT, P2PGPU_TEST_MAX_MODEL_GIB) on the real Qwen2.5-0.5B with both stages on Vulkan, before using them on the PC with Qwen2.5-32B.

## How it was run

Vulkan build as in run 2026-11-17_091053Z; GGML_VK_VISIBLE_DEVICES=0 P2PGPU_TEST_STAGE_BACKEND=vulkan P2PGPU_TEST_SPLIT=16 P2PGPU_TEST_MAX_MODEL_GIB=2; ctest -j2.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 50.8 s.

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

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_124621Z_sharded_b0085b4`
