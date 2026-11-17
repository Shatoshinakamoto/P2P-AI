# 2026-11-17_091251Z_sandbox-images_bee8953 — Cloud build of sandbox dev-core-ubi9 (re-run 3, gcc 11.5.0-17.el9_9)

- **Date (UTC) / duration:** 2026-11-17T09:12:51Z / 26.4 s
- **Requested by / task or thread:** Finish housekeeping and leftover work
- **Commit / branch / PR:** bee89530dcc39d515c415935b6848facaf4af4c0 / not recorded
- **Area / components under test:** sandbox-images (build test)
- **Machine:** cloud container

## What was tested and why

dev-core-ubi9 runner image after the gcc pin update

## How it was run

scratch Dockerfile copy of the updated Dockerfile: proxy CA as a BuildKit secret written into ubi.repo for the install RUN only; base from registry.access.redhat.com by the same digest (projects/input)

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 26.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `bee89530dcc3` and run the commands in `command.txt` in an environment like the one in `environment.md`.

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
- `projects/input/queue4.out`: test project as it was given to the test
- `projects/input/queue4.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_091251Z_sandbox-images_bee8953`
