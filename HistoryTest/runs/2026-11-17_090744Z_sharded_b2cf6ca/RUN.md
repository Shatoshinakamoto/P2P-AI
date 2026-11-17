# 2026-11-17_090744Z_sharded_b2cf6ca — S1: C++ runtime ctest, CPU build, real model, stages through the new scheduler path

- **Date (UTC) / duration:** 2026-11-17T09:07:44Z / 47.4 s
- **Requested by / task or thread:** thread:split-models-gpu-S1
- **Commit / branch / PR:** b2cf6ca3a15e52541c03061df5ecca895575820f / claude/project-thread-6ls8ie
- **Area / components under test:** sharded (integration test)
- **Machine:** cloud container

## What was tested and why

Regression check of the GPU-stage change on the CPU build: every ctest suite, including the real-model two-stage test (CPU stages now run through ggml_backend_sched) and the new --backend/--gpu-device parser cases.

## How it was run

Build: -DP2PGPU_WITH_LLAMA=ON, llama.cpp 8642541b from a git checkout of the pinned commit (github tarballs are blocked in the cloud), zstd/lz4/libsodium from git at the pinned commits. Model qwen2.5-0.5b-instruct-q4_0.gguf, SHA-256 7671c0c3...daf6ed. ctest -j2.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 47.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cmake -S P2P-AI-Distributed/CPP -B build -G Ninja -DCMAKE_BUILD_TYPE=Release -DP2PGPU_WITH_LLAMA=ON && cmake --build build && P2PGPU_TEST_MODEL=<gguf> P2PGPU_TEST_MODEL_SHA256=7671c0c3...daf6ed ctest --test-dir build

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/LastTest.log`: log of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_090744Z_sharded_b2cf6ca`
