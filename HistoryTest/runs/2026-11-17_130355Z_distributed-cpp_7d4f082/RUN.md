# 2026-11-17_130355Z_distributed-cpp_7d4f082 — PR 569 (sharded GPU runtime) with main merged: C++ build and ctest

- **Date (UTC) / duration:** 2026-11-17T13:03:55Z / 0.6 s
- **Requested by / task or thread:** Finish housekeeping and leftover work (merger)
- **Commit / branch / PR:** 7d4f08236861819cbde3af1debd443a1e7a0b8c1 / 569
- **Area / components under test:** distributed-cpp (unit test)
- **Machine:** cloud container

## What was tested and why

P2P-AI-Distributed/CPP default build (no llama, no GPU) and ctest after merging main into the sharded runtime PR; real-model sections skip without P2PGPU_TEST_MODEL

## How it was run

cmake Release, build, ctest --output-on-failure; build dir in scratch

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 1; duration 0.6 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 1.

## How to reproduce

Check out commit `7d4f08236861` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_130355Z_distributed-cpp_7d4f082`
