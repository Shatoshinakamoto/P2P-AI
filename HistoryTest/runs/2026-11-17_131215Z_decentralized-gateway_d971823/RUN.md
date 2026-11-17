# 2026-11-17_131215Z_decentralized-gateway_d971823 — PR 559 (re-run): gateway-core and decentralized gateway tests

- **Date (UTC) / duration:** 2026-11-17T13:12:15Z / 4.8 s
- **Requested by / task or thread:** Finish housekeeping and leftover work (merger)
- **Commit / branch / PR:** d971823c403924604f66c663a6962a03ba5302bc / 559
- **Area / components under test:** decentralized-gateway (unit test)
- **Machine:** cloud container

## What was tested and why

decentralized/gateway-core (the moved TypeScript gateway) and decentralized/gateway that builds on it

## How it was run

npm ci && npm test in each

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 63, failed 0, skipped 0 (packages); exit code 2; duration 4.8 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 2.

## How to reproduce

Check out commit `d971823c4039` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_131215Z_decentralized-gateway_d971823`
