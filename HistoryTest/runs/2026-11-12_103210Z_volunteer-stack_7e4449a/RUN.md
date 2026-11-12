# 2026-11-12_103210Z_volunteer-stack_7e4449a — V3 guard upstream check (round rd11, not reachable)

- **Date (UTC) / duration:** 2026-11-12T10:32:10Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** 7e4449a / not recorded
- **Area / components under test:** volunteer-stack (manual test)
- **Machine:** user PC (Windows)

## What was tested and why

docker compose logs ollama-guard to show the guard upstream is host.docker.internal.

## How it was run

Run right after V2.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs` on 2026-11-12T10:58:49Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

The stack never started (V2 setup failed), so the logs hold only compose interpolation errors.

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

Not a product result: precondition (V2) not met.

## Verdict: invalid

no stack was up to inspect

## How to reproduce

Check out commit `7e4449a` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/v3/rd11-v2-ps.log`: log of the run
- `logs/v3/rd11-v3-guard.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_103210Z_volunteer-stack_7e4449a`
