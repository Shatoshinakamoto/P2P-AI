# 2026-11-17_084940Z_sandbox-images_cc11aa0-2 — Cloud build of sandbox dev-core-ubuntu2604 (re-run)

- **Date (UTC) / duration:** 2026-11-17T08:49:40Z / 1179.1 s
- **Requested by / task or thread:** Finish housekeeping and leftover work
- **Commit / branch / PR:** cc11aa061e9dc99aa299a532f931d72f4498127e / not recorded
- **Area / components under test:** sandbox-images (build test)
- **Machine:** cloud container

## What was tested and why

dev-core-ubuntu2604 runner image

## How it was run

scratch Dockerfile copy with the cloud proxy CA as a BuildKit secret, digest-pinned bases via mirrors (projects/input)

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 1179.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `cc11aa061e9d` and run the commands in `command.txt` in an environment like the one in `environment.md`.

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
- `projects/input/queue.out`: test project as it was given to the test
- `projects/input/queue.sh`: test project as it was given to the test
- `projects/input/queue2.out`: test project as it was given to the test
- `projects/input/queue2.sh`: test project as it was given to the test
- `projects/input/queue3.out`: test project as it was given to the test
- `projects/input/queue3.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_084940Z_sandbox-images_cc11aa0-2`
