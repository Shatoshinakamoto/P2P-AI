# 2026-11-21_161833Z_docs_390e707 — API route coverage, its unit tests and the docs bundle check after the status refresh

- **Date (UTC) / duration:** 2026-11-21T16:18:33Z / 1.8 s
- **Requested by / task or thread:** Finish the P2P-AI roadmap thread
- **Commit / branch / PR:** 390e70725ff1ca53321437fd1c623bf6ff8b94a5 / claude/project-thread-2jylpu
- **Area / components under test:** docs (scan test)
- **Machine:** cloud container

## What was tested and why

Checks that every route the services serve is named in docs/api (check_api_docs), that the checker's own tests pass after adding client_only entries, and that DOCUMENTATION.md matches the pages.

## How it was run

Cloud Linux container, Python 3, repository scripts only.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 1.8 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

python3 scripts/check_api_docs.py && python3 -m pytest -q scripts/test_check_api_docs.py scripts/test_build_docs_bundle.py && python3 scripts/build_docs_bundle.py --check

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_161833Z_docs_390e707`
