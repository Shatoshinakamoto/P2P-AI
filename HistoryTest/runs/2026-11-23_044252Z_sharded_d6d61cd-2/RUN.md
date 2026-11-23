# 2026-11-23_044252Z_sharded_d6d61cd-2 — Windows cross-build of the whole C++ runtime with mTLS (MinGW-w64 13, OpenSSL 4.1.0): all 17 programs link

- **Date (UTC) / duration:** 2026-11-23T04:42:52Z / not recorded
- **Requested by / task or thread:** split-sessions-S5
- **Commit / branch / PR:** d6d61cd2 / claude/project-thread-6ls8ie
- **Area / components under test:** sharded (build test)
- **Machine:** cloud container

## What was tested and why

Compile and link check of the native Windows port (Winsock mTLS, DACL file checks, stage worker and head, test_mtls) before the PC run. Not a run: the .exe files were not executed here.

## How it was run

x86_64-w64-mingw32-g++-posix 13.2 (Ubuntu), MSYS2 packages mingw-w64-x86_64-openssl 4.1.0-1, libsodium 1.0.22-3, lz4 1.11.1-2, zstd 1.5.7-2 (headers and import libs), P2PGPU_WITH_LLAMA=OFF, -Werror on, clean build.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

221 of 221 build steps, 17 executables, no warnings promoted to errors.

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

See BUILD.md (Windows) or build natively on Windows with MSYS2.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/windows-cross-build.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_044252Z_sharded_d6d61cd-2`
