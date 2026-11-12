# 2026-11-12_145501Z_decentralized-gateway_b198ad8 — Gateway unit tests after merging main (child hubs)

- **Date (UTC) / duration:** 2026-11-12T14:55:01Z / 33.1 s
- **Requested by / task or thread:** Add opt-in gateway and node discovery
- **Commit / branch / PR:** b198ad804b7ce6d1d70e59f90eef29334ca86151 / not recorded
- **Area / components under test:** decentralized-gateway (unit test)
- **Machine:** cloud container

## What was tested and why

Gateway suite after merge with main 9512bae and the child-hub kind

## How it was run

npm test in decentralized/gateway

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 76, failed 0, skipped 0 (packages); exit code 0; duration 33.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `b198ad804b7c` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_145501Z_decentralized-gateway_b198ad8`
