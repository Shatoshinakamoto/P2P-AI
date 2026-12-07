# 2026-12-06_204524Z_desktop_749f675 — Desktop ui-smoke: fails at its first test, same with and without the licence-store change

- **Date (UTC) / duration:** 2026-12-06T20:45:24Z / not recorded
- **Requested by / task or thread:** licence routing thread (desktop licence store)
- **Commit / branch / PR:** 749f6752ffaf3f4ec6c938b97e0623345c1b77a7 / not recorded
- **Area / components under test:** desktop (e2e test)
- **Machine:** cloud container

## What was tested and why

Not described.

## How it was run

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

First test 'Open loads the options list and draws the groups' times out (locator.fill 30 s) and the page closes, so every later test fails. Same result with the change stashed (desk-smoke0.log, baseline) and applied (desk-smoke.log); not caused by the licence store. Not investigated further in this thread.

## Verdict: fail

No reason recorded.

## How to reproduce

Check out commit `749f6752ffaf` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/desk-smoke.log`: log of the run
- `logs/desk-smoke0.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-06_204524Z_desktop_749f675`
