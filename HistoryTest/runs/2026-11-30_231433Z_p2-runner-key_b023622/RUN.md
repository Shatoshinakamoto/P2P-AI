# 2026-11-30_231433Z_p2-runner-key_b023622 — Runner key copy + panel check kept: unit tests

- **Date (UTC) / duration:** 2026-11-30T23:14:33Z / 9.4 s
- **Requested by / task or thread:** ADR-037 P2 click-through fixes
- **Commit / branch / PR:** b023622a070f5f577f2d46ddc1bc29b088bfb3f8 / 642
- **Area / components under test:** p2-runner-key (unit test)
- **Machine:** cloud container

## What was tested and why

Tests for the two fixes found in the PC click-through: winjobs::key_ok/own_gateway (core), setup.sh --windows-jobs (9 tests), WinJobs panel (tsc + 23 UI tests), Tauri shell compiles.

## How it was run

bash cloud-tests.sh in the repo root (Linux cloud container).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 9, failed 0, skipped 0 (tests); exit code 0; duration 9.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `b023622a070f` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-30_231433Z_p2-runner-key_b023622`
