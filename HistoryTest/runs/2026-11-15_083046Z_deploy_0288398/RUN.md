# 2026-11-15_083046Z_deploy_0288398 — Embedding model wiring: compose interpolation, hardening check, harness compile

- **Date (UTC) / duration:** 2026-11-15T08:30:46Z / 0.5 s
- **Requested by / task or thread:** Optimize GPU model and test runs
- **Commit / branch / PR:** 0288398e6696c7a509ebcc48776400fc887d6081 / not recorded
- **Area / components under test:** deploy (integration test)
- **Machine:** cloud container

## What was tested and why

P2P_EMBED_MODEL reaches the node's served models, the gateway's GATEWAY_CONTEXT_POOL_EMBED_MODEL and the harness; empty keeps the old behaviour; Compose hardening still passes.

## How it was run

bash scripts/check_embed_wiring.sh in a cloud container (docker compose config, compose-hardening-check.py).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 0.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `0288398e6696` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_083046Z_deploy_0288398`
