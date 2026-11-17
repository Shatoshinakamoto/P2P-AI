# 2026-11-17_091006Z_sharded_8639108 — S1 re-run: C++ runtime ctest, CPU build, real model

- **Date (UTC) / duration:** 2026-11-17T09:10:06Z / 47.2 s
- **Requested by / task or thread:** thread:split-models-gpu-S1
- **Commit / branch / PR:** 86391084e625b5b4e3fba7efd3d7f0e2a5c68085 / claude/project-thread-6ls8ie
- **Area / components under test:** sharded (integration test)
- **Machine:** cloud container

## What was tested and why

Same as run 2026-11-17_090744Z, at the commit with the test_inference expectation fix.

## How it was run

Same build and model as run 2026-11-17_090744Z (CPU build, -DP2PGPU_WITH_LLAMA=ON, pinned deps from git, Qwen2.5-0.5B Q4_0 SHA-256 7671c0c3...daf6ed). ctest -j2.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 47.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

P2PGPU_TEST_MODEL=<gguf> P2PGPU_TEST_MODEL_SHA256=... ctest --test-dir build

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/LastTest.log`: log of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_091006Z_sharded_8639108`
