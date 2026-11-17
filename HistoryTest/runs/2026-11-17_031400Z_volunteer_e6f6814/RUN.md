# 2026-11-17_031400Z_volunteer_e6f6814 — PC dk18: Windows toolkits stage build, all four downloaded and hash-checked

- **Date (UTC) / duration:** 2026-11-17T03:14:00Z / not recorded
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** e6f6814f / not recorded
- **Area / components under test:** volunteer (build test)
- **Machine:** user PC (Windows)

## What was tested and why

docker build --target toolkits with git,python,node,pwsh from the publishers; the default with none; a refused list

## How it was run

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

All four downloaded (Git for Windows and PowerShell from GitHub, Python from python.org, Node.js from nodejs.org) and matched their pinned SHA-256; sha256sum inside the image agrees; the default build has an empty toolkits folder with an empty lock; the list git;id is refused with exit 2

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

Windows VM toolkits after the dk17 fix

## How to reproduce

Check out commit `e6f6814f` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/dk18-toolkits.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_031400Z_volunteer_e6f6814`
