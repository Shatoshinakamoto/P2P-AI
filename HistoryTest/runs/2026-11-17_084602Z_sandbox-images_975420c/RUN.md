# 2026-11-17_084602Z_sandbox-images_975420c — Cloud build of sandbox-dev-all-debian12

- **Date (UTC) / duration:** 2026-11-17T08:46:02Z / 144.2 s
- **Requested by / task or thread:** Finish housekeeping and leftover work
- **Commit / branch / PR:** 975420cda5447fa921ede1da732f1435aabe32d9 (plus uncommitted changes) / not recorded
- **Area / components under test:** sandbox-images (build test)
- **Machine:** cloud container

## What was tested and why

First Linux-host build of the combined dev-all-debian12 runner image

## How it was run

same scratch-copy method as the desktop-commander build (copy and script in projects/input)

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 2; duration 144.2 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 2.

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
- `projects/input/Dockerfile.dev-core-debian12`: test project as it was given to the test
- `projects/input/Dockerfile.dev-core-ubi9`: test project as it was given to the test
- `projects/input/Dockerfile.dev-core-ubuntu2604`: test project as it was given to the test
- `projects/input/all.out`: test project as it was given to the test
- `projects/input/build.sh`: test project as it was given to the test
- `projects/input/dc.out`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_084602Z_sandbox-images_975420c`
