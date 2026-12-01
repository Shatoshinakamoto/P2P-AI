# 2026-12-01_044536Z_p4-pc-manual-rerun_217e48f — INVALID: manual test-all re-runs on 217e48f2 and main 5a129d54 with a wrong PATH

- **Date (UTC) / duration:** 2026-12-01T04:45:36Z / not recorded
- **Requested by / task or thread:** ADR-037 P4 desktop config + gateway sandbox thread
- **Commit / branch / PR:** 217e48f2 / 644
- **Area / components under test:** p4-pc-manual-rerun (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

Manual re-runs of test-all started 03:51Z (PR head) and 04:07Z (main).

## How it was run

local_ci.py once started from the desktop-commander shell, whose PATH holds C:\Program Files\Git\ucrt64\bin.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Runtime C++: 10 of 13 tests exit 0xc0000139 and CMake ABI detection failed on both commits. Cause: the UCRT libstdc++-6.dll from Git for Windows loaded into MSVCRT-built binaries. Harness fault, not a product result.

passed not counted, failed 10, skipped not counted.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: invalid

Harness environment fault (wrong PATH), results say nothing about the code.

## How to reproduce

Check out commit `217e48f2` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/pc-644-statuses.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-01_044536Z_p4-pc-manual-rerun_217e48f`
