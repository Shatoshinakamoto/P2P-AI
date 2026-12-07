# 2026-12-07_094936Z_api-docs_1ea7925 — API docs check after the master-signed verified list

- **Date (UTC) / duration:** 2026-12-07T09:49:36Z / 0.3 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 1ea7925acbd369fdd13a6da4e4fea656df954304 (plus uncommitted changes) / not recorded
- **Area / components under test:** api-docs (scan test)
- **Machine:** cloud container

## What was tested and why

scripts/check_api_docs.py (every served route documented)

## How it was run

python3 scripts/check_api_docs.py

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 0.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `1ea7925acbd3` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_094936Z_api-docs_1ea7925`
