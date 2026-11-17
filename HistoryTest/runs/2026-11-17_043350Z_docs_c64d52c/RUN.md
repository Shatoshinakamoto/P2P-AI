# 2026-11-17_043350Z_docs_c64d52c — Link check of the IDE plan, ADR-029 and docs index after the answers

- **Date (UTC) / duration:** 2026-11-17T04:33:50Z / 0.0 s
- **Requested by / task or thread:** Plan an agentic IDE for the network
- **Commit / branch / PR:** c64d52c31d454713b14ad7d1d9a1d0267326907d / 525
- **Area / components under test:** docs (other test)
- **Machine:** cloud container

## What was tested and why

Every relative link in the updated plan page, DECISIONS.md and the docs index resolves to a file.

## How it was run

python3 linkcheck.py on the three pages (script saved as artifact).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 0.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

python3 linkcheck.py docs/restructure/agentic-ide-plan.md docs/DECISIONS.md docs/README.md

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/linkcheck.py`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_043350Z_docs_c64d52c`
