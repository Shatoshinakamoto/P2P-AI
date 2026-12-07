# 2026-12-07_082918Z_native-web_96a668c — Native web tools e2e, --web brokered, after merging main (Linux, cloud)

- **Date (UTC) / duration:** 2026-12-07T08:29:18Z / 14.6 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 96a668cea6d8f1bcb121c0ec6ba436490b27840d / not recorded
- **Area / components under test:** native-web (e2e test)
- **Machine:** cloud container

## What was tested and why

Brokered NB7 web runner end to end on the merged branch

## How it was run

scripts/native_sandbox_e2e.py --web brokered as the non-root user nbtest

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 14.6 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `96a668cea6d8` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_082918Z_native-web_96a668c`
