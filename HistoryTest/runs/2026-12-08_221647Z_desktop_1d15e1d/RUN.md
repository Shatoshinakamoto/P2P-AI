# 2026-12-08_221647Z_desktop_1d15e1d — setup-bundle.list check after refresh

- **Date (UTC) / duration:** 2026-12-08T22:16:47Z / 0.1 s
- **Requested by / task or thread:** claude
- **Commit / branch / PR:** 1d15e1d386a4d2e6404a8ad29db3e0e2196c8397 / PR 718
- **Area / components under test:** desktop (other test)
- **Machine:** cloud container

## What was tested and why

PC local-ci/desktop failed at setup_bundle.py (list not current, also on main 5e8c5d35); list regenerated, check re-run

## How it was run

python3 -I scripts/setup_bundle.py check

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 0.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

python3 -I scripts/setup_bundle.py check

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-08_221647Z_desktop_1d15e1d`
