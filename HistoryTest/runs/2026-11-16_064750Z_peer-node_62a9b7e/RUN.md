# 2026-11-16_064750Z_peer-node_62a9b7e — Compose hardening and volunteer options checks after the dns_opt change

- **Date (UTC) / duration:** 2026-11-16T06:47:50Z / 2.9 s
- **Requested by / task or thread:** DNS bound for volunteer nodes (enterprise-release thread)
- **Commit / branch / PR:** 62a9b7e14e5b832ac57cd5c9647707937601c2d6 (plus uncommitted changes) / local/peer-node-dns
- **Area / components under test:** peer-node (scan test)
- **Machine:** user PC (Windows)

## What was tested and why

scripts/compose-hardening-check.py on the peer-node (default and direct-gateway), integration and volunteer stacks, and the volunteer options checks, after adding dns_opt to the node services.

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 2.9 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `62a9b7e14e5b` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-16_064750Z_peer-node_62a9b7e`
