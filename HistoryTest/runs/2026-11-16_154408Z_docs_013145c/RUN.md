# 2026-11-16_154408Z_docs_013145c — Link check after recording ADR-026

- **Date (UTC) / duration:** 2026-11-16T15:44:08Z / 0.0 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 013145c45e3ffbeafc3684df298fb1ee9e55bd65 / PR 512
- **Area / components under test:** docs (manual test)
- **Machine:** cloud container

## What was tested and why

Relative links and anchors in the plan page, the restructure goals page and DECISIONS.md resolve after the decisions were written in

## How it was run

The stdlib link checker attached as artifact

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 0.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

python3 HistoryTest/runs/<this run>/artifacts/doc_linkcheck.py docs/restructure/desktop-visibility-and-redesign.md docs/restructure/README.md docs/DECISIONS.md

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/doc_linkcheck.py`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-16_154408Z_docs_013145c`
