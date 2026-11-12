# 2026-11-12_152344Z_decentralized-directory-image_c5cf47e — Build the directory image

- **Date (UTC) / duration:** 2026-11-12T15:23:44Z / 0.3 s
- **Requested by / task or thread:** Add opt-in gateway and node discovery
- **Commit / branch / PR:** c5cf47ec4dc7bbf0c2a58be146b9cefc6c6ee68c / not recorded
- **Area / components under test:** decentralized-directory-image (build test)
- **Machine:** cloud container

## What was tested and why

docker build of deploy/Dockerfile.directory (pinned base via mirror.gcr.io by the same digest; proxy CA as a BuildKit secret)

## How it was run

docker build --network host -f deploy/Dockerfile.directory with a build-context override

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 0.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `c5cf47ec4dc7` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_152344Z_decentralized-directory-image_c5cf47e`
