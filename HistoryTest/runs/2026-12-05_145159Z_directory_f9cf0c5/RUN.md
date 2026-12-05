# 2026-12-05_145159Z_directory_f9cf0c5 — Directory limiter LRU eviction (AUD-P2P-12 / AUD-PRV-01)

- **Date (UTC) / duration:** 2026-12-05T14:51:59Z / 4.6 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** f9cf0c5526e81224d18151a7fc4319815be4b7ff (plus uncommitted changes) / not recorded
- **Area / components under test:** directory (unit test)
- **Machine:** cloud container

## What was tested and why

decentralized/directory unit tests incl. new flood test: a throttled source stays throttled while 1,000 new sources arrive; LRU order; bound; clock step back

## How it was run

cd decentralized/directory && npm ci --ignore-scripts && npm test

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 15, failed 0, skipped 0 (packages); exit code 0; duration 4.6 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `f9cf0c5526e8` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-05_145159Z_directory_f9cf0c5`
