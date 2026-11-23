# 2026-11-23_065901Z_sharded_73f55e5 — C++ stage programs: test_mtls and ctest on Linux, clean Windows cross-build

- **Date (UTC) / duration:** 2026-11-23T06:59:01Z / not recorded
- **Requested by / task or thread:** split sessions S5 thread
- **Commit / branch / PR:** 73f55e5a / claude/project-thread-6ls8ie
- **Area / components under test:** sharded (unit test)
- **Machine:** cloud container

## What was tested and why

OWNER RIGHTS acceptance, permission fix messages, --max-model-bytes parsing; the full CPP ctest suite; all 17 Windows programs build.

## How it was run

test_mtls and ctest in the Linux build; ninja clean then ninja in the MinGW cross-build folder.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

test_mtls 326 passed 0 failed; ctest 19 of 19; Windows cross-build 221 of 221 steps, 17 .exe files.

passed 345, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

All passed.

## How to reproduce

ctest --test-dir <build>; ninja -C <mingw build> -t clean && ninja -C <mingw build>

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/ctest.log`: log of the run
- `logs/test_mtls.log`: log of the run
- `logs/windows-cross-build.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_065901Z_sharded_73f55e5`
