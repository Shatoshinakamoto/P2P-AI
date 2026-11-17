# 2026-11-17_085509Z_sharded_7d7ef72 — S0: C++ runtime ctest with the real Qwen2.5-0.5B model, CPU, two stages in one process

- **Date (UTC) / duration:** 2026-11-17T08:55:09Z / 45.7 s
- **Requested by / task or thread:** thread: split models across machines with GPU backends (S0)
- **Commit / branch / PR:** 7d7ef7239b51e15d7253a20d1bafa16446267a77 / claude/project-thread-6ls8ie
- **Area / components under test:** sharded (integration test)
- **Machine:** cloud container

## What was tested and why

First recorded real-model run of the two-stage split runtime (sharded_inference real-model section) before any GPU change. Baseline for the GPU stage work.

## How it was run

Built P2P-AI-Distributed/CPP with -DP2PGPU_WITH_LLAMA=ON against llama.cpp 8642541b (git checkout of the pinned commit, since the github tarball download is blocked in the cloud), zstd/lz4/libsodium from git at the pinned commits. Model qwen2.5-0.5b-instruct-q4_0.gguf rev 9217f5db, SHA-256 7671c0c3...daf6ed. ctest --test-dir build -j2.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 45.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cmake -S P2P-AI-Distributed/CPP -B build -G Ninja -DCMAKE_BUILD_TYPE=Release -DP2PGPU_WITH_LLAMA=ON; P2PGPU_TEST_MODEL=<gguf> P2PGPU_TEST_MODEL_SHA256=7671c0c3...daf6ed ctest --test-dir build

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/LastTest.log`: log of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_085509Z_sharded_7d7ef72`
