# 2026-11-21_173741Z_e2e-tiers_14344f0 — Tier routing e2e on the Go node port, real Ollama

- **Date (UTC) / duration:** 2026-11-21T17:37:41Z / 271.1 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 14344f096b6b2cf8e8e699599503be086408fee3 / not recorded
- **Area / components under test:** e2e-tiers (e2e test)
- **Machine:** cloud container

## What was tested and why

Climb, tiered (notes stages + apex synthesis), distributed cluster and usage with 3 Go nodes and 1 HTTP distributed node

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 271.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `14344f096b6b` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_173741Z_e2e-tiers_14344f0`
