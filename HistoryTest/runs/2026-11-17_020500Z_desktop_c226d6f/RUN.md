# 2026-11-17_020500Z_desktop_c226d6f — PC build dk13: Agent runs and saving gateway settings (Windows, release exe)

- **Date (UTC) / duration:** 2026-11-17T02:05:00Z / not recorded
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** c226d6f2 / not recorded
- **Area / components under test:** desktop (build test)
- **Machine:** user PC (Windows)

## What was tested and why

Full Windows build at c226d6f2: npm ci, type check, view tests, audit, core and shell fmt, clippy -D warnings, Rust tests (incl. gwsettings), release exe.

## How it was run

dk13-build.cmd, run hidden; log redacted (volume label, serial)

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 58, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Check out commit `c226d6f2` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/dk13/dk13.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_020500Z_desktop_c226d6f`
