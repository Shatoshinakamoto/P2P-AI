# 2026-11-15_200817Z_node-typescript_202df90 — Diagnostic: the same lookups with resolver options timeout:1 attempts:2

- **Date (UTC) / duration:** 2026-11-15T20:08:17Z / 45.9 s
- **Requested by / task or thread:** TypeScript node stall after a backend crash (enterprise-release thread)
- **Commit / branch / PR:** 202df90a59a540db973c977b6c7b4589908c6e8a / local/ts-crash-stall
- **Area / components under test:** node-typescript (other test)
- **Machine:** user PC (Windows)

## What was tested and why

The measurement of 2026-11-15_200609Z_node-typescript_202df90 again, with Docker's --dns-opt timeout:1 --dns-opt attempts:2 (written to the containers' resolv.conf), to see whether the resolver options bound the lookup of a stopped container's name.

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 45.9 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `202df90a59a5` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_200817Z_node-typescript_202df90`
