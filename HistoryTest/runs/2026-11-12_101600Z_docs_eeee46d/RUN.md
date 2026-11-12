# 2026-11-12_101600Z_docs_eeee46d — DOCUMENTATION.md is up to date with docs/ at this commit

- **Date (UTC) / duration:** 2026-11-12T10:16:00Z / 0.2 s
- **Requested by / task or thread:** Clean up project docs and layout
- **Commit / branch / PR:** eeee46d311416b6ad6337bbfefbabf15483d217a / claude/project-thread-rlz1bm
- **Area / components under test:** docs (build test)
- **Machine:** cloud container

## What was tested and why

The committed DOCUMENTATION.md must equal a fresh build from every Markdown page, so readers of the single file see the current docs.

## How it was run

python3 -I scripts/build_docs_bundle.py --check: builds in memory and exits 1 if the committed file differs, 0 if it is current.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 0.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

python3 -I scripts/build_docs_bundle.py --check

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_101600Z_docs_eeee46d`
