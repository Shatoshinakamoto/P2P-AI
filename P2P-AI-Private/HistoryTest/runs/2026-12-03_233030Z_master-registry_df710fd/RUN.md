# 2026-12-03_233030Z_master-registry_df710fd — Master registry: P7-S1..S3, protocol pin 0a0ef43 (P7-F2)

- **Date (UTC) / duration:** 2026-12-03T23:30:30Z / 9.0 s
- **Requested by / task or thread:** P2P-AI brainstorm Pass 7 (local mirror)
- **Commit / branch / PR:** df710fde / P2P-AI#658
- **Area / components under test:** master-registry (unit test)
- **Machine:** cloud container

## What was tested and why

master/registry unit tests after the client-address, probe-pacing and connect-budget fixes and the protocol pin bump

## How it was run

bash master/scripts/sync_protocol.sh <P2P-AI checkout> at PROTOCOL_PIN; npm ci; npm test

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 34, failed 0, skipped 0 (packages); exit code 0; duration 9.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `df710fde` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-03_233030Z_master-registry_df710fd`
