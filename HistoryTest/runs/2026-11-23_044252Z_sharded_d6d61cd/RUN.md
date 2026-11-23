# 2026-11-23_044252Z_sharded_d6d61cd — C++ runtime on Linux after the Windows port and ChatML prompts: test_mtls 317/0, test_sharded 141/0 (real 0.5B), ctest 1

- **Date (UTC) / duration:** 2026-11-23T04:42:52Z / not recorded
- **Requested by / task or thread:** split-sessions-S5
- **Commit / branch / PR:** d6d61cd2 / claude/project-thread-6ls8ie
- **Area / components under test:** sharded (unit test)
- **Machine:** cloud container

## What was tested and why

Regression check of the mTLS transport, stage worker and head after the Winsock port, the secure_file module (seed and trust file checks) and the OpenSSL 4 compatibility changes; ChatML prompt parsing and token-id marker insertion with the real Qwen2.5-0.5B tokenizer.

## How it was run

Cloud CPU build with -DP2PGPU_WITH_LLAMA=ON, OpenSSL 3.0.13, GCC on Linux x86_64. P2PGPU_TEST_MODEL=qwen2.5-0.5b-instruct-q4_0.gguf.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

test_mtls 317 passed 0 failed; test_sharded 141 passed 0 failed; ctest 19 of 19 passed.

passed 477, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

cmake -S P2P-AI-Distributed/CPP -B build -DP2PGPU_WITH_LLAMA=ON && cmake --build build && run the commands.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/ctest.log`: log of the run
- `logs/test_mtls.log`: log of the run
- `logs/test_sharded.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_044252Z_sharded_d6d61cd`
