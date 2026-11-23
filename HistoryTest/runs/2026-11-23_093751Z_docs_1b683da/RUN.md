# 2026-11-23_093751Z_docs_1b683da — Docs checks for the Nexus Engine integration design (ADR-033), rerun

- **Date (UTC) / duration:** 2026-11-23T09:37:51Z / 0.3 s
- **Requested by / task or thread:** claude
- **Commit / branch / PR:** 1b683da6ac1697af9a0a627f8e37e221b6b249b6 / claude/project-thread-hevqxa
- **Area / components under test:** docs (other test)
- **Machine:** cloud container

## What was tested and why

Gateway API docs coverage (web skipped: 3 routes missing on main already), DOCUMENTATION.md freshness, relative links and the ADR-033 anchor of the new design page

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 1; duration 0.3 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 1.

## How to reproduce

Check out commit `1b683da6ac16` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_093751Z_docs_1b683da`
