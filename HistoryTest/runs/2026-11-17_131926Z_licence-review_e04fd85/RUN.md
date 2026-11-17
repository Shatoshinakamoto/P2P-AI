# 2026-11-17_131926Z_licence-review_e04fd85 — PR 559: licence report after merging the punch requirements

- **Date (UTC) / duration:** 2026-11-17T13:19:26Z / 3.1 s
- **Requested by / task or thread:** Finish housekeeping and leftover work (merger)
- **Commit / branch / PR:** e04fd858440608cb45d4ec1d6f2748bd951bef8c (plus uncommitted changes) / 559
- **Area / components under test:** licence-review (scan test)
- **Machine:** cloud container

## What was tested and why

Regenerate docs/files/dependency-licences.md: retired gateways removed, node-punch requirements added by main

## How it was run

scripts/licence_review.py --when 2026-11-17 (exit 1 while one package needs review)

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 1; duration 3.1 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 1.

## How to reproduce

Check out commit `e04fd8584406` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `artifacts/dependency-licences.md`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_131926Z_licence-review_e04fd85`
