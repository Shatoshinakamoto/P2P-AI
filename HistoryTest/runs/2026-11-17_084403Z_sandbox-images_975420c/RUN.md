# 2026-11-17_084403Z_sandbox-images_975420c — Cloud build of sandbox-desktop-commander-debian12 (bases from mirror.gcr.io)

- **Date (UTC) / duration:** 2026-11-17T08:44:03Z / 48.0 s
- **Requested by / task or thread:** Finish housekeeping and leftover work
- **Commit / branch / PR:** 975420cda5447fa921ede1da732f1435aabe32d9 / not recorded
- **Area / components under test:** sandbox-images (build test)
- **Machine:** cloud container

## What was tested and why

First Linux-host build of the desktop-commander-debian12 runner image; the previous try hit Docker Hub 429

## How it was run

docker build of a scratch Dockerfile copy with the cloud proxy CA as a BuildKit secret, digest-pinned bases from mirror.gcr.io (copy and script in projects/input)

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 48.0 s.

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
- `projects/input/Dockerfile.desktop-commander-debian12`: test project as it was given to the test
- `projects/input/Dockerfile.dev-all-debian12`: test project as it was given to the test
- `projects/input/build.sh`: test project as it was given to the test
- `projects/input/dc.out`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_084403Z_sandbox-images_975420c`
