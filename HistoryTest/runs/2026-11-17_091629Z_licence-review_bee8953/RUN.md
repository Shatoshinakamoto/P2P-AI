# 2026-11-17_091629Z_licence-review_bee8953 — Dependency licence report regenerated after Next.js 16.4.6

- **Date (UTC) / duration:** 2026-11-17T09:16:29Z / 3.7 s
- **Requested by / task or thread:** Finish housekeeping and leftover work
- **Commit / branch / PR:** bee89530dcc39d515c415935b6848facaf4af4c0 / not recorded
- **Area / components under test:** licence-review (scan test)
- **Machine:** cloud container

## What was tested and why

Regenerate docs/files/dependency-licences.md over every lockfile

## How it was run

scripts/licence_review.py --when 2026-11-17 (exit 1 expected while one package needs review)

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 1; duration 3.7 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 1.

## How to reproduce

Check out commit `bee89530dcc3` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/dependency-licences.md`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_091629Z_licence-review_bee8953`
