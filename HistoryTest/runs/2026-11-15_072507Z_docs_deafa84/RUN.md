# 2026-11-15_072507Z_docs_deafa84 — Docs checks after the roles change

- **Date (UTC) / duration:** 2026-11-15T07:25:07Z / 0.6 s
- **Requested by / task or thread:** Restructure around one volunteer Docker setup and desktop app
- **Commit / branch / PR:** deafa847da83ebd9ccf334ac320d037b8c66d05a / claude/project-thread-ewve7w
- **Area / components under test:** docs (other test)
- **Machine:** cloud container

## What was tested and why

Bundle current, API docs check, links in the changed pages.

## How it was run

bash doccheck.sh (in artifacts/)

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 0.6 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

bash artifacts/doccheck.sh of this run, from the repository root.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/doccheck.sh`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_072507Z_docs_deafa84`
