# 2026-11-12_115510Z_volunteer-stack_f4f4db1 — V3 ollama-guard upstream is host-only (round rd15)

- **Date (UTC) / duration:** 2026-11-12T11:55:10Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** f4f4db18 / 385
- **Area / components under test:** volunteer-stack (manual test)
- **Machine:** user PC (Windows)

## What was tested and why

docker compose logs ollama-guard with the V2 stack up.

## How it was run

Read right after V2.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs` on 2026-11-12T12:21:37Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

ollama-guard listening on <private ip>:11434, upstream host.docker.internal:11434; health probes ok.

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

none

## Verdict: pass

upstream is host.docker.internal only

## How to reproduce

Check out commit `f4f4db18` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/v3/rd15-v3-guard.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_115510Z_volunteer-stack_f4f4db1`
