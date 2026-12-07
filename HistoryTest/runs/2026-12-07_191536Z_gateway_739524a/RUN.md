# 2026-12-07_191536Z_gateway_739524a — ADR-053 step 4: Go gateway + accounts bounded security state (full suites)

- **Date (UTC) / duration:** 2026-12-07T19:15:36Z / 167.8 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 739524abf0ec3ec4e0c390eefb3bbbabc91f02cb / not recorded
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

Full Go gateway, accounts and the rest of the gateway module after the limiter/lockout/rendezvous/pacing maps were changed to evict instead of clear and to key IPv6 by /64

## How it was run

go test ./... -count=1 in P2P-AI-Gateways/Go

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 8, failed 0, skipped 3 (packages); exit code 0; duration 167.8 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `739524abf0ec` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_191536Z_gateway_739524a`
