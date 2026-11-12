# 2026-11-12_101531Z_docs_be4dff7 — Relative link and anchor check of the new and changed docs and DOCUMENTATION.md

- **Date (UTC) / duration:** 2026-11-12T10:15:31Z / 0.5 s
- **Requested by / task or thread:** Clean up project docs and layout
- **Commit / branch / PR:** be4dff7a1a95d3cdb77030f346450c35c0ba8dd2 / claude/project-thread-rlz1bm
- **Area / components under test:** docs (manual test)
- **Machine:** cloud container

## What was tested and why

Every relative Markdown link and #anchor in the new and changed pages (README, tutorial.md, dockers.md, deploy READMEs, docs/README, docs/api, protocol and history READMEs, the new command pages, project READMEs, CONTRIBUTING, DEPLOYMENT, the tutorial pointer pages) and in the generated DOCUMENTATION.md must point at a file and heading that exist.

## How it was run

A small scratch checker (kept in artifacts/linkcheck.py) strips fenced code, finds [text](target) links, skips URLs with a scheme, and checks the file exists and, for .md targets, that the anchor matches a heading. It prints 'bad: N' and the bad links.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

bad: 0 means no broken link or anchor.

passed not counted, failed not counted, skipped not counted; exit code 0; duration 0.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

python3 -I HistoryTest/runs/<this run>/artifacts/linkcheck.py README.md tutorial.md dockers.md DOCUMENTATION.md ...

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/linkcheck.py`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_101531Z_docs_be4dff7`
