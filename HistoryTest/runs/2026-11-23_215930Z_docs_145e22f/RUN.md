# 2026-11-23_215930Z_docs_145e22f — Docs checks after recording S1-S6 answers (ADR-035)

- **Date (UTC) / duration:** 2026-11-23T21:59:30Z / 1.6 s
- **Requested by / task or thread:** claude
- **Commit / branch / PR:** 145e22f1ca5884b322bb496497698560c75f0e17 / PR 636
- **Area / components under test:** docs (other test)
- **Machine:** cloud container

## What was tested and why

DOCUMENTATION.md freshness, relative links, API docs coverage (no routes added), OSV lookup

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 3, failed 0, skipped 0; exit code 0; duration 1.6 s.

## Failures and analysis

check_api_docs: same 4 routes missing on main f90d67d, not from this PR

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `145e22f1ca58` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_215930Z_docs_145e22f`
