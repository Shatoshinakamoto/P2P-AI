# 2026-11-16_064114Z_peer-node_3453c84 — setup.sh compose tests on the Windows PC (invalid: WSL bash)

- **Date (UTC) / duration:** 2026-11-16T06:41:14Z / 5.1 s
- **Requested by / task or thread:** DNS bound for volunteer nodes (enterprise-release thread)
- **Commit / branch / PR:** 3453c84f4b4b765b08209a13082e4eea28af2d48 (plus uncommitted changes) / local/peer-node-dns
- **Area / components under test:** peer-node (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

scripts/test_peer_node_relay.py and scripts/test_volunteer_roles.py with the dns_opt change, to check the rendered layouts.

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 1; duration 5.1 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: invalid

The command ended with exit code 1.

## How to reproduce

Check out commit `3453c84f4b4b` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-16_064114Z_peer-node_3453c84`
