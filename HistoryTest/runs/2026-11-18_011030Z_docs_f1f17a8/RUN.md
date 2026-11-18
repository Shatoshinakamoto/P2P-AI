# 2026-11-18_011030Z_docs_f1f17a8 — Docs bundle and link checks after merging main into PR 597

- **Date (UTC) / duration:** 2026-11-18T01:10:30Z / 0.3 s
- **Requested by / task or thread:** Claude (housekeeping thread)
- **Commit / branch / PR:** f1f17a8df5f28b51b1259e729f72f7a282070e9d (plus uncommitted changes) / PR #597 merged with main
- **Area / components under test:** docs (manual test)
- **Machine:** cloud container

## What was tested and why

build_docs_bundle.py --check after the merge; the user guide and screenshots are docs only

## How it was run

python3 scripts/build_docs_bundle.py --check

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 0.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

python3 scripts/build_docs_bundle.py --check

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-18_011030Z_docs_f1f17a8`
