# 2026-11-23_070122Z_gateway_3f1621c — PC after-fix run: format_check tests pass on Windows with the rustfmt path fix

- **Date (UTC) / duration:** 2026-11-23T07:01:22Z / not recorded
- **Requested by / task or thread:** roadmap rank 8 thread (cleanup PR 626 check)
- **Commit / branch / PR:** 3f1621cf / 626
- **Area / components under test:** gateway (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

Checks the fix for the rust checker's Windows path failure found at b5f07f52.

## How it was run

Windows PC, hidden cmd window (run-f626.cmd): checkout of 3f1621cf; go test -count=1 -v -run FormatCheck ./internal/gateway/ with python3 and rustfmt on PATH (clang-format not installed).

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

3 tests passed: TestBuildFormatCheck, TestFormatProgramsFitTheRunner (all 5 programs under the 4096-byte limit), TestFormatCheckWithRealTools (go, rust and whitespace checkers run; c checker not run because clang-format is not installed).

passed 3, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Run run-f626.cmd at 3f1621cf on a Windows PC with rustfmt installed.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/f626-go.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_070122Z_gateway_3f1621c`
