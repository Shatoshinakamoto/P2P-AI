# 2026-11-15_064137Z_docs_f19586d — Docs checks after the host-Ollama-first change

- **Date (UTC) / duration:** 2026-11-15T06:41:37Z / 0.6 s
- **Requested by / task or thread:** Restructure around one volunteer Docker setup and desktop app
- **Commit / branch / PR:** f19586d51c98f93ef30ced51624823cf889c72a8 / claude/project-thread-ewve7w
- **Area / components under test:** docs (other test)
- **Machine:** cloud container

## What was tested and why

DOCUMENTATION.md regenerated, API docs check, and relative links in the changed pages (restructure plan, volunteer setup command, volunteer feature, changelog, security log).

## How it was run

bash doccheck.sh (in artifacts/) from the repository root.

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

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_064137Z_docs_f19586d`
