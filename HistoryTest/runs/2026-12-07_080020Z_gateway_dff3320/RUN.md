# 2026-12-07_080020Z_gateway_dff3320 — Go gateway vet + tests, PR 675 after main (CWF-16) merged in

- **Date (UTC) / duration:** 2026-12-07T08:00:20Z / 143.3 s
- **Requested by / task or thread:** ADR-039 M9/M10 thread
- **Commit / branch / PR:** dff3320ab85ad20dcec872fca4af899944fcdf0a / PR-675
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

Whole Go gateway before merging PR 675

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 8, failed 0, skipped 3 (packages); exit code 0; duration 143.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `dff3320ab85a` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_080020Z_gateway_dff3320`
