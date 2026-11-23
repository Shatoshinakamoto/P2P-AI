# 2026-11-23_070122Z_gateway_b5f07f5 — PC before-fix run: format_check rust checker fails on Windows at PR 626 head

- **Date (UTC) / duration:** 2026-11-23T07:01:22Z / not recorded
- **Requested by / task or thread:** roadmap rank 8 thread (cleanup PR 626 check)
- **Commit / branch / PR:** b5f07f52 / 626
- **Area / components under test:** gateway (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

local-ci on the PC failed TestFormatCheckWithRealTools for PR 626. This run reproduces the failure at the PR head before the fix.

## How it was run

Windows PC, hidden cmd window (run-f626b.cmd): checkout of b5f07f52; go test -count=1 -v -run FormatCheck ./internal/gateway/ with python3 and rustfmt on PATH.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

TestFormatCheckWithRealTools failed: program map[checker:rust cwd:r]: exit status 1.

passed 0, failed 1, skipped not counted.

## Failures and analysis

rustfmt on Windows names files as \\?\C:\... extended paths; os.path.relpath raised ValueError comparing them with C:\..., so the rust checker's Python program exited 1. Fixed in 3f1621cf (see the after-fix run recorded next).

## Verdict: fail

No reason recorded.

## How to reproduce

Run run-f626b.cmd at b5f07f52 on a Windows PC with rustfmt installed.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/f626-before.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_070122Z_gateway_b5f07f5`
