# 2026-11-12_101512Z_docs_be4dff7 — API docs checker tests and full route check after merging main

- **Date (UTC) / duration:** 2026-11-12T10:15:12Z / 0.3 s
- **Requested by / task or thread:** Clean up project docs and layout
- **Commit / branch / PR:** be4dff7a1a95d3cdb77030f346450c35c0ba8dd2 / claude/project-thread-rlz1bm
- **Area / components under test:** docs (unit test)
- **Machine:** cloud container

## What was tested and why

Re-check after merging the latest main: the 15 unit tests of scripts/check_api_docs.py, then the checker itself over the whole repository, which fails if any route in the source has no entry in docs/api/.

## How it was run

python3 -I scripts/test_check_api_docs.py; the last test runs the checker on the real repository and must find 0 missing routes.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 15, failed 0, skipped 0 (tests); exit code 0; duration 0.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

python3 -I scripts/test_check_api_docs.py && python3 -I scripts/check_api_docs.py

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_101512Z_docs_be4dff7`
