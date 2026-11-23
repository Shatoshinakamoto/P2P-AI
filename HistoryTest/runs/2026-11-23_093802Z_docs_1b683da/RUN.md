# 2026-11-23_093802Z_docs_1b683da — Docs checks for the Nexus Engine integration design (ADR-033), third run

- **Date (UTC) / duration:** 2026-11-23T09:38:02Z / 0.5 s
- **Requested by / task or thread:** claude
- **Commit / branch / PR:** 1b683da6ac1697af9a0a627f8e37e221b6b249b6 / claude/project-thread-hevqxa
- **Area / components under test:** docs (other test)
- **Machine:** cloud container

## What was tested and why

Gateway API docs coverage (web: 3 routes already missing on main), DOCUMENTATION.md freshness, relative links and the ADR-033 anchor of the new design page

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 1, failed 0, skipped 0 (packages); exit code 0; duration 0.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `1b683da6ac16` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_093802Z_docs_1b683da`
