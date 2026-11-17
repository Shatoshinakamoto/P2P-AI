# 2026-11-17_030930Z_volunteer_ceb78be — PC dk17: Windows toolkits stage build (found a bug)

- **Date (UTC) / duration:** 2026-11-17T03:09:30Z / not recorded
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** ceb78beb / not recorded
- **Area / components under test:** volunteer (build test)
- **Machine:** user PC (Windows)

## What was tested and why

docker build --target toolkits with all four toolkits; a refused list

## How it was run

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

The build failed: mkdir: can't create directory /out/toolkits (the parent did not exist). This would have broken every --windows image build, also with no toolkits. The bad list was refused with exit 2 as designed.

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

fetch-toolkits.sh did not create the output's parent; fixed in e6f6814f and checked in dk18

## Verdict: fail

Windows VM toolkits

## How to reproduce

Check out commit `ceb78beb` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/dk17-toolkits.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_030930Z_volunteer_ceb78be`
