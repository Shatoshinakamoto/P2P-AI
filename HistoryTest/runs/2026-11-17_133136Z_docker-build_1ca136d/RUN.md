# 2026-11-17_133136Z_docker-build_1ca136d — Dependabot 587: docker build deploy/Dockerfile.directory

- **Date (UTC) / duration:** 2026-11-17T13:31:36Z / 2.9 s
- **Requested by / task or thread:** Finish housekeeping and leftover work (merger)
- **Commit / branch / PR:** 1ca136d85dab8975ea7c39e409151edaa49cc443 / 587
- **Area / components under test:** docker-build (build test)
- **Machine:** cloud container

## What was tested and why

deploy/Dockerfile.directory builds on the bumped base digest

## How it was run

docker build with mirror.gcr.io contexts of the same digests and the proxy CA as a BuildKit secret

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 2.9 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `1ca136d85dab` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_133136Z_docker-build_1ca136d`
