# 2026-11-17_090920Z_sandbox-images_cc11aa0 — Cloud build of sandbox dev-core-ubi9 (re-run 2)

- **Date (UTC) / duration:** 2026-11-17T09:09:20Z / 3.1 s
- **Requested by / task or thread:** Finish housekeeping and leftover work
- **Commit / branch / PR:** cc11aa061e9dc99aa299a532f931d72f4498127e / not recorded
- **Area / components under test:** sandbox-images (build test)
- **Machine:** cloud container

## What was tested and why

dev-core-ubi9 runner image

## How it was run

scratch Dockerfile copy: proxy CA as a BuildKit secret, written into ubi.repo as sslcacert for the install RUN only and removed after; base from registry.access.redhat.com by the same digest (projects/input)

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 1; duration 3.1 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 1.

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

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_090920Z_sandbox-images_cc11aa0`
