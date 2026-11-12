# 2026-11-12_012802Z_deploy_b8dcffa — Compose hardening check after the self-training variables

- **Date (UTC) / duration:** 2026-11-12T01:28:02Z / 0.4 s
- **Requested by / task or thread:** Design idle-time network self-training
- **Commit / branch / PR:** b8dcffaaae343869a57606316f8e4633a18324c4 / not recorded
- **Area / components under test:** deploy (scan test)
- **Machine:** cloud container

## What was tested and why

The three Compose files that start node containers still pass the repository's hardening check after the six P2P_NODE_SELF_TRAINING* variables were added to their node services.

## How it was run

scripts/compose-hardening-check.py --placeholders on docker-compose.yml, deploy/compose.yml and deploy/peer-node/compose.yml, one after the other.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 0.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

python3 scripts/compose-hardening-check.py -f <file> --placeholders

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_012802Z_deploy_b8dcffa`
