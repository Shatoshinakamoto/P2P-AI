# 2026-12-01_014514Z_p3-pc-local-ci_11562a9 — local-ci desktop check on 11562a9b: rustc crash

- **Date (UTC) / duration:** 2026-12-01T01:45:14Z / not recorded
- **Requested by / task or thread:** Claude
- **Commit / branch / PR:** 11562a9b / PR 643
- **Area / components under test:** p3-pc-local-ci (build test)
- **Machine:** user PC (Windows)

## What was tested and why

Scheduled desktop check (cargo clippy --all-targets)

## How it was run

PC scheduled task 'P2P-AI local checks'

Only a written report of this run is available here: the raw logs are not in this folder.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

step 7 cargo clippy exit 101: rustc STATUS_ACCESS_VIOLATION compiling dependency aho-corasick 1.1.5; no project code reached

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: invalid

compiler crash in a third-party dependency while other heavy Go suites ran on the same PC; not a result about the code

## How to reproduce

Check out commit `11562a9b` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-01_014514Z_p3-pc-local-ci_11562a9`
