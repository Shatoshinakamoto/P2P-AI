# 2026-11-17_030600Z_volunteer_9a7ed61 — Website overlay keeps the Compose project valid under setup's probe profile

- **Date (UTC) / duration:** 2026-11-17T03:06:00Z / 0.4 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 9a7ed613b6322bdfa675261c9882f1916afd4d58 (plus uncommitted changes) / not recorded
- **Area / components under test:** volunteer (integration test)
- **Machine:** cloud container

## What was tested and why

docker compose config with --profile probe and --profile gateway on the fixed compose.website.yml; the file before the fix reproduces dk16's error

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 0.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `9a7ed613b632` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_030600Z_volunteer_9a7ed61`
