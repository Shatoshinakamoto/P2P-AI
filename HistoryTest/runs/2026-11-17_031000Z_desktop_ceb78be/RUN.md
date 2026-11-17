# 2026-11-17_031000Z_desktop_ceb78be — PC dk17: desktop app build (Linux list, toolkits, Select all, live logs, website option)

- **Date (UTC) / duration:** 2026-11-17T03:10:00Z / not recorded
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** ceb78beb / not recorded
- **Area / components under test:** desktop (build test)
- **Machine:** user PC (Windows)

## What was tested and why

npm ci, check, test; core cargo test; shell fmt, clippy -D warnings, cargo test; npm run release

## How it was run

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

every step exit 0; release exe built

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

Build check of everything since dk14

## How to reproduce

Check out commit `ceb78beb` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/dk17.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_031000Z_desktop_ceb78be`
