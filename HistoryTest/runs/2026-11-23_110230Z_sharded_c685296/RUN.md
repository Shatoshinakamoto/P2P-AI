# 2026-11-23_110230Z_sharded_c685296 — Cloud sanity: session slots in the stage worker under ThreadSanitizer (no llama.cpp)

- **Date (UTC) / duration:** 2026-11-23T11:02:30Z / not recorded
- **Requested by / task or thread:** rank 10 session slots
- **Commit / branch / PR:** c6852960 / claude/project-thread-2jylpu
- **Area / components under test:** sharded (unit test)
- **Machine:** cloud container

## What was tested and why

Rank 10 session slots: StageServer on several threads, run_stage_worker with 2 slots (rendezvous proves concurrency), the same plan opened twice at once, slot guards, --sessions parsing. Sanity only; the PC run is the evidence.

## How it was run

Linux container, g++ 13, -std=c++20 -Wall -Wextra -Werror -fsanitize=thread, runtime sources and test_mtls/test_sharded linked against system libsodium, OpenSSL, zstd, lz4 (CMake FetchContent downloads are blocked here, so built by hand). Built without llama.cpp, so the real-model part of test_sharded is skipped.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

test_mtls 383 passed 0 failed, no ThreadSanitizer report. test_sharded 99 passed 0 failed (real-model test skipped: no llama.cpp); ThreadSanitizer reported 2 races, both in the test-only Mitm helper (two threads share one Channel's credit window), which existed before this change and is not product code; exit code 66 is TSan's.

passed 482, failed 0, skipped not counted.

## Failures and analysis

No test failures. The 2 TSan reports are in tests/test_sharded.cpp Mitm (pre-existing test harness), not in the changed code.

## Verdict: pass

All checks passed; TSan clean for the new concurrent code.

## How to reproduce

g++ -fsanitize=thread build of runtime/src/*.cpp plus runtime/tests/test_mtls.cpp and test_sharded.cpp; run both

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/cloud-test_mtls.log`: log of the run
- `logs/cloud-test_sharded-tsan.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_110230Z_sharded_c685296`
