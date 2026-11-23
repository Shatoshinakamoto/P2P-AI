# 2026-11-23_082354Z_sharded_4e1fb82 — Unit tests for the resident head: C++ serve protocol and flags, Go resident runner

- **Date (UTC) / duration:** 2026-11-23T08:23:54Z / not recorded
- **Requested by / task or thread:** resident split head follow-up
- **Commit / branch / PR:** 4e1fb826 / claude/project-thread-6ls8ie
- **Area / components under test:** sharded (unit test)
- **Machine:** cloud container

## What was tested and why

parse_serve_request and serve flags (malformed, oversized, leading zeros, controls in details); the Go resident runner against a fake head (reuse, refusal keeps the head, deadline kill and restart, crash, oversize answer length, start failures, argument and config checks).

## How it was run

Linux build of CPP; MinGW cross-build; Go tests incl. race detector three times; Windows and macOS vet.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

test_mtls 358 passed 0 failed; ctest 19/19; Windows cross-build 17 programs; Go shard + splitlocal 31 PASS (7 new resident tests), race x3 ok; Windows vet+build ok; macOS vet ok.

passed 409, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

All passed.

## How to reproduce

ctest --test-dir <build>; cd P2P-AI-Nodes/Go && go test -race ./internal/shard/

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/r-cpp.log`: log of the run
- `logs/r-go.log`: log of the run
- `logs/r-wincross.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_082354Z_sharded_4e1fb82`
