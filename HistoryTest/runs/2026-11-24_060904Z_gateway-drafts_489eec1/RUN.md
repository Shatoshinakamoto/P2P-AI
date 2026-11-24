# 2026-11-24_060904Z_gateway-drafts_489eec1 — PC local-ci test-all on the U4a head

- **Date (UTC) / duration:** 2026-11-24T06:09:04Z / not recorded
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 489eec14 / PR 636
- **Area / components under test:** gateway-drafts (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

scripts/local_ci.py test-all on the PC for PR 636 head 489eec14 (ADR-035 U4a sync through drafts)

## How it was run

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\local-ci\runs\2026-11-24_060904Z_Shatoshinakamoto__P2P-AI_489eec145f94\test-all.log` on 2026-11-24T06:23:52Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Go gateway (incl. drafts_sync_test.go) ok 208.1 s and all Go modules ok. Stopped at Runtime C++: MinGW GCC 16.2.0 internal compiler error (segfault) compiling the unchanged runtime/tests/test_sharded.cpp; the same file built on 5d0b647e at 05:39Z and no C++ file changed between the two commits. Compiler crash, not a code failure.

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

No reason recorded.

## How to reproduce

Check out commit `489eec14` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/test-all.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-24_060904Z_gateway-drafts_489eec1`
