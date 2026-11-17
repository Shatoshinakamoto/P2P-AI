# 2026-11-17_021545Z_desktop_d7f1d7f — PC build dk14: validate overlay fix, test gateway image rebuilt (Windows, release exe)

- **Date (UTC) / duration:** 2026-11-17T02:15:45Z / not recorded
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** d7f1d7f9 / not recorded
- **Area / components under test:** desktop (build test)
- **Machine:** user PC (Windows)

## What was tested and why

Full Windows build at d7f1d7f9 plus a rebuild of the dk7 test setup's gateway image from the same commit's Go source.

## How it was run

dk14-build.cmd, run hidden; log redacted (volume label, serial)

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 58, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Check out commit `d7f1d7f9` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/dk14/dk14.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_021545Z_desktop_d7f1d7f`
