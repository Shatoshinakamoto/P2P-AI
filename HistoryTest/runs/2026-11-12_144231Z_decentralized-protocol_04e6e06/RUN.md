# 2026-11-12_144231Z_decentralized-protocol_04e6e06 — Placement mirror against the shared vectors

- **Date (UTC) / duration:** 2026-11-12T14:42:31Z / 1.1 s
- **Requested by / task or thread:** Add opt-in gateway and node discovery
- **Commit / branch / PR:** 04e6e06c61bc1b64a33a5c3ba3ef71ee4e52c7fb / not recorded
- **Area / components under test:** decentralized-protocol (unit test)
- **Machine:** cloud container

## What was tested and why

TypeScript placement mirror: u values, order, scores (1e-12 relative) and placed members for every case of vectors/placement.json, plus protocol suite

## How it was run

npm test in decentralized/protocol

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 10, failed 0, skipped 0 (packages); exit code 0; duration 1.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `04e6e06c61bc` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_144231Z_decentralized-protocol_04e6e06`
