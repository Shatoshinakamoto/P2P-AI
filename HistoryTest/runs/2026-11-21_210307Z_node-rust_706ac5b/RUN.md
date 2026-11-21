# 2026-11-21_210307Z_node-rust_706ac5b — PC local-ci test-all on PR 614: Rust status_timeout fails on Windows

- **Date (UTC) / duration:** 2026-11-21T21:03:07Z / not recorded
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 706ac5b / PR 614
- **Area / components under test:** node-rust (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

The PC's local-ci test-all check on PR 614 head 706ac5b

## How it was run

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 1, failed 4, skipped not counted.

## Failures and analysis

4 of 5 Rust status_timeout tests: a Windows socket read time-out (os error 10060) was not recognised as a read time-out, because the check matched ureq's Linux text

## Verdict: fail

No reason recorded.

## How to reproduce

Check out commit `706ac5b` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/pc614-rust-excerpt.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_210307Z_node-rust_706ac5b`
