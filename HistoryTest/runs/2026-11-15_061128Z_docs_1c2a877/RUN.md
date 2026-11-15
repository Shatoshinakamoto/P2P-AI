# 2026-11-15_061128Z_docs_1c2a877 — Restructure plan docs: bundle, API docs and link checks

- **Date (UTC) / duration:** 2026-11-15T06:11:28Z / 0.7 s
- **Requested by / task or thread:** Restructure around one volunteer Docker setup and desktop app
- **Commit / branch / PR:** 1c2a877c1b52d5c480281a4a915e6ccc53aad1bd / claude/project-thread-ewve7w
- **Area / components under test:** docs (other test)
- **Machine:** cloud container

## What was tested and why

Docs-only change: the restructure plan (docs/restructure/), ADR-025, README, index, changelog and GUI roadmap. Checks that DOCUMENTATION.md is regenerated, the API docs check still passes, and every relative link in the new and changed pages resolves.

## How it was run

bash doccheck.sh (kept in artifacts/) from the repository root: build_docs_bundle.py --check, check_api_docs.py, and a small link check over the changed pages. No code changed, so no unit tests apply.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 0.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

From the repository root: bash artifacts/doccheck.sh of this run.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/doccheck.sh`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_061128Z_docs_1c2a877`
