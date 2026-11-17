# 2026-11-17_131755Z_accounts_8482f97 — PR 559 final: hub accounts end-to-end with the moved TLS pair

- **Date (UTC) / duration:** 2026-11-17T13:17:55Z / 42.1 s
- **Requested by / task or thread:** Finish housekeeping and leftover work (merger)
- **Commit / branch / PR:** 8482f97e0e89552831e5a12f85dc9451372d27bb / 559
- **Area / components under test:** accounts (e2e test)
- **Machine:** cloud container

## What was tested and why

scripts/hub_accounts_e2e.py reads the TLS test pair from decentralized/gateway-core

## How it was run

python3 scripts/hub_accounts_e2e.py

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 42.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `8482f97e0e89` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_131755Z_accounts_8482f97`
