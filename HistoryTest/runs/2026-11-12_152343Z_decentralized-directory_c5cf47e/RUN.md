# 2026-11-12_152343Z_decentralized-directory_c5cf47e — Directory unit tests incl. direct HTTPS

- **Date (UTC) / duration:** 2026-11-12T15:23:43Z / 1.3 s
- **Requested by / task or thread:** Add opt-in gateway and node discovery
- **Commit / branch / PR:** c5cf47ec4dc7bbf0c2a58be146b9cefc6c6ee68c / not recorded
- **Area / components under test:** decentralized-directory (unit test)
- **Machine:** cloud container

## What was tested and why

Directory suite: hostile publishers, listing, HTTPS with DIRECTORY_TLS_* and a refused TLS 1.1 handshake

## How it was run

npm test in decentralized/directory

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 8, failed 0, skipped 0 (packages); exit code 0; duration 1.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `c5cf47ec4dc7` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_152343Z_decentralized-directory_c5cf47e`
