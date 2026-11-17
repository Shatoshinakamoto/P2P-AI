# 2026-11-17_084845Z_desktop-commander_975420c — Desktop Commander real stack on the Linux-built image

- **Date (UTC) / duration:** 2026-11-17T08:48:45Z / 47.8 s
- **Requested by / task or thread:** Finish housekeeping and leftover work
- **Commit / branch / PR:** 975420cda5447fa921ede1da732f1435aabe32d9 / not recorded
- **Area / components under test:** desktop-commander (e2e test)
- **Machine:** cloud container

## What was tested and why

scripts/desktop_commander_stack_e2e.py on the first real build of sandbox desktop-commander-debian12

## How it was run

default options

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 47.8 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `975420cda544` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_084845Z_desktop-commander_975420c`
