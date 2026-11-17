# 2026-11-17_030419Z_volunteer_16e1629 — Windows toolkits: setup flags, fetch-toolkits refusals, lock shape, options check

- **Date (UTC) / duration:** 2026-11-17T03:04:19Z / 3.3 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 16e16294c85043a108f3847816b6c2148522711c / not recorded
- **Area / components under test:** volunteer (unit test)
- **Machine:** cloud container

## What was tested and why

16 setup tests incl. toolkits need --windows, fetch-toolkits.sh refuses bad lists and http URLs, toolkits.lock shape; options.json check; Dockerfile pins

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 16, failed 0, skipped 0 (tests); exit code 0; duration 3.3 s.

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

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_030419Z_volunteer_16e1629`
