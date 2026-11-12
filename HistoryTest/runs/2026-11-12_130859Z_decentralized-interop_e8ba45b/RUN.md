# 2026-11-12_130859Z_decentralized-interop_e8ba45b — Network map against a real Go federation hub

- **Date (UTC) / duration:** 2026-11-12T13:08:59Z / 5.4 s
- **Requested by / task or thread:** Add opt-in gateway and node discovery
- **Commit / branch / PR:** e8ba45b658fa8561ae3534c1ad495e26dec2d402 / not recorded
- **Area / components under test:** decentralized-interop (integration test)
- **Machine:** cloud container

## What was tested and why

Decentralized gateway joins a real Go federation-hub, answers a hub request, and GET /v1/admin/hub lists it as a connected trusted member without leaking the key

## How it was run

node decentralized/gateway/scripts/interop-go-hub.mjs <fedhub binary built from cmd/federation-hub>

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 5.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `e8ba45b658fa` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_130859Z_decentralized-interop_e8ba45b`
