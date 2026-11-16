# 2026-11-15_200609Z_node-typescript_202df90 — Diagnostic: lookup time of a stopped container's name per resolver (Docker Desktop)

- **Date (UTC) / duration:** 2026-11-15T20:06:09Z / 78.9 s
- **Requested by / task or thread:** TypeScript node stall after a backend crash (enterprise-release thread)
- **Commit / branch / PR:** 202df90a59a540db973c977b6c7b4589908c6e8a / local/ts-crash-stall
- **Area / components under test:** node-typescript (other test)
- **Machine:** user PC (Windows)

## What was tested and why

Why the TypeScript node's first lookup of a killed backend's name took 7.95 s (2026-11-15_200014Z_load_202df90) while the other nodes take about 3.4 s: a throwaway network with one killed container, then glibc getent (ubuntu:26.04) and Node.js dns.lookup / dns.resolve4 (node:22-trixie-slim, the TypeScript node's base) timed against its name.

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 78.9 s.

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

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_200609Z_node-typescript_202df90`
