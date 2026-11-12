# 2026-11-12_112600Z_volunteer-stack_91d5aec — V3 ollama-guard upstream is host-only on Windows (round rd13)

- **Date (UTC) / duration:** 2026-11-12T11:26:00Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** 91d5aec / not recorded
- **Area / components under test:** volunteer-stack (manual test)
- **Machine:** user PC (Windows)

## What was tested and why

docker compose logs ollama-guard while the V2 stack was up: is the upstream the host and nothing else?

## How it was run

Read right after V2.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs` on 2026-11-12T11:32:53Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Log line: ollama-guard listening on <private ip>:11434, upstream host.docker.internal:11434; the health probe GET /api/version answered ok. No LAN address appears as the upstream.

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

none

## Verdict: pass

the guard upstream is host.docker.internal only

## How to reproduce

Check out commit `91d5aec` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/v3/rd13-v3-guard.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_112600Z_volunteer-stack_91d5aec`
