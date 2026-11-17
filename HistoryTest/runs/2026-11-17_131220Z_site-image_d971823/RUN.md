# 2026-11-17_131220Z_site-image_d971823 — PR 559 (re-run): docker build of deploy/Dockerfile.site (gateway-core moved)

- **Date (UTC) / duration:** 2026-11-17T13:12:20Z / 73.4 s
- **Requested by / task or thread:** Finish housekeeping and leftover work (merger)
- **Commit / branch / PR:** d971823c403924604f66c663a6962a03ba5302bc / 559
- **Area / components under test:** site-image (build test)
- **Machine:** cloud container

## What was tested and why

The site image builds from the new decentralized/gateway-core path

## How it was run

docker build -f deploy/Dockerfile.site .; the digest-pinned node base taken from mirror.gcr.io (Docker Hub rate limit), same digest

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 1; duration 73.4 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 1.

## How to reproduce

Check out commit `d971823c4039` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_131220Z_site-image_d971823`
