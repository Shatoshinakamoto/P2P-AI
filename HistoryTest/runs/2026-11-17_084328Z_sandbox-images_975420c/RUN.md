# 2026-11-17_084328Z_sandbox-images_975420c — Cloud build of sandbox-desktop-commander-debian12

- **Date (UTC) / duration:** 2026-11-17T08:43:28Z / 1.7 s
- **Requested by / task or thread:** Finish housekeeping and leftover work
- **Commit / branch / PR:** 975420cda5447fa921ede1da732f1435aabe32d9 / not recorded
- **Area / components under test:** sandbox-images (build test)
- **Machine:** cloud container

## What was tested and why

First Linux-host build of the desktop-commander-debian12 runner image (never built before)

## How it was run

docker build of a scratch copy of deploy/Dockerfile.sandbox.desktop-commander-debian12 with the cloud proxy CA as a BuildKit secret on every RUN (copy in projects/input)

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 1; duration 1.7 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 1.

## How to reproduce

Check out commit `975420cda544` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/Dockerfile.desktop-commander-debian12`: test project as it was given to the test
- `projects/input/Dockerfile.dev-all-debian12`: test project as it was given to the test
- `projects/input/build.sh`: test project as it was given to the test
- `projects/input/dc.out`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_084328Z_sandbox-images_975420c`
