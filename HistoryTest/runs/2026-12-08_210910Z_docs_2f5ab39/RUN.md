# 2026-12-08_210910Z_docs_2f5ab39 — Offline security lab design docs checks (ADR-063 accepted)

- **Date (UTC) / duration:** 2026-12-08T21:09:10Z / 1.0 s
- **Requested by / task or thread:** claude
- **Commit / branch / PR:** 2f5ab39243d155a958c95f412efd055c891c51d2 / PR 718
- **Area / components under test:** docs (other test)
- **Machine:** cloud container

## What was tested and why

Docs-only update recording L1-L7 answers: docs bundle up to date, API docs coverage, relative links

## How it was run

bash doccheck.sh (in projects/input)

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 1.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

bash HistoryTest/runs/<this run>/projects/input/doccheck.sh from the repo root

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/doccheck.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-08_210910Z_docs_2f5ab39`
