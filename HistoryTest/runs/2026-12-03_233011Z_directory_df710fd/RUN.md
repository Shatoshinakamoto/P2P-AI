# 2026-12-03_233011Z_directory_df710fd — Directory: P7-S1 trusted-proxy client address, P7-S3 rendezvous budget and IPv6 /64

- **Date (UTC) / duration:** 2026-12-03T23:30:11Z / 6.6 s
- **Requested by / task or thread:** brainstorm Pass 7
- **Commit / branch / PR:** df710fde2c6b5aae348304e8ed201fa612380ca4 / 658
- **Area / components under test:** directory (unit test)
- **Machine:** cloud container

## What was tested and why

decentralized/directory unit tests after P7-S1 (client_ip.ts) and P7-S3 (rateKey, never-clear connect budget)

## How it was run

npm ci done; npm test (tsc, then node --test on directory, client_ip and rendezvous tests)

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 24, failed 0, skipped 0 (packages); exit code 0; duration 6.6 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `df710fde2c6b` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-03_233011Z_directory_df710fd`
