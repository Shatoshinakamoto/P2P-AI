# 2026-12-05_135206Z_local-ci_8c27026 — PC local-ci test-all on PR 656 head 8c270260

- **Date (UTC) / duration:** 2026-12-05T13:52:06Z / 0.0 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 8c270260 / PR 656
- **Area / components under test:** local-ci (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

Full test-all on Windows PC via local-ci after merging main

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Go, Python, C++ steps passed; Web lint failed on licence-panel.tsx:131 (code from main, not this PR)

passed not counted, failed not counted, skipped not counted; exit code 0; duration 0.0 s.

## Failures and analysis

react/no-unescaped-entities at licence-panel.tsx:131:82

## Verdict: fail

The command ended with exit code 0.

## How to reproduce

Check out commit `8c270260` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `logs/pc-test-all-excerpt.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-05_135206Z_local-ci_8c27026`
