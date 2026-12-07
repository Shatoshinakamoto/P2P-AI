# 2026-12-07_080426Z_gateway-coord-federation_f8bce26 — CWF-17 hub queues across members + full gateway suite

- **Date (UTC) / duration:** 2026-12-07T08:04:26Z / 149.7 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** f8bce260f734066cf2d92e339fd58f059df43db7 / not recorded
- **Area / components under test:** gateway-coord-federation (integration test)
- **Machine:** cloud container

## What was tested and why

Shared hub resource joined from two member gateways and the hub; cross-site wake on release; refusals; idle member waiters; plus regression of all Go packages

## How it was run

go vet; go test -v -run TestCoord (13 tests) in internal/gateway; go test ./... in P2P-AI-Gateways/Go

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 13, failed 0, skipped 0 (tests); exit code 0; duration 149.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `f8bce260f734` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_080426Z_gateway-coord-federation_f8bce26`
