# 2026-11-17_030423Z_volunteer_16e1629 — fetch-toolkits.sh: real Node.js download matches its pin; a wrong pin is refused

- **Date (UTC) / duration:** 2026-11-17T03:04:23Z / 1.2 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 16e16294c85043a108f3847816b6c2148522711c / not recorded
- **Area / components under test:** volunteer (integration test)
- **Machine:** cloud container

## What was tested and why

downloads node-v26.13.1-x64.msi from nodejs.org and checks the pinned SHA-256; a lock with a wrong hash exits 4 and keeps nothing

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 1.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `16e16294c850` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_030423Z_volunteer_16e1629`
