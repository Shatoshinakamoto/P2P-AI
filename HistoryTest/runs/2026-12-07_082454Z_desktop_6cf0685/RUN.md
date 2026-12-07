# 2026-12-07_082454Z_desktop_6cf0685 — ADR-038 E5: desktop core split_info tests + app typecheck

- **Date (UTC) / duration:** 2026-12-07T08:24:54Z / 4.4 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 6cf06858905696079e7012bd98c9c00e102d5d44 / not recorded
- **Area / components under test:** desktop (unit test)
- **Machine:** cloud container

## What was tested and why

core split.rs reads the engine choice and the last run's engine from split/run.json (allow-listed, cleaned); the Split page types

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 4.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `6cf068589056` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_082454Z_desktop_6cf0685`
