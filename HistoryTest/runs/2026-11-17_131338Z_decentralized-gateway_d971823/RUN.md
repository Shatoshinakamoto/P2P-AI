# 2026-11-17_131338Z_decentralized-gateway_d971823 — PR 559 (re-run): decentralized gateway tests with protocol built

- **Date (UTC) / duration:** 2026-11-17T13:13:38Z / 37.4 s
- **Requested by / task or thread:** Finish housekeeping and leftover work (merger)
- **Commit / branch / PR:** d971823c403924604f66c663a6962a03ba5302bc / 559
- **Area / components under test:** decentralized-gateway (unit test)
- **Machine:** cloud container

## What was tested and why

decentralized/gateway on top of the moved gateway-core, with decentralized/protocol built first

## How it was run

npm ci + build in protocol, gateway-core; npm ci && npm test in gateway

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 81, failed 0, skipped 0 (packages); exit code 0; duration 37.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `d971823c4039` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_131338Z_decentralized-gateway_d971823`
