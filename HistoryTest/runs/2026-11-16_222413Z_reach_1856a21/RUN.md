# 2026-11-16_222413Z_reach_1856a21 — Relay settings in setup.sh, options.json and join files; p2preach keygen (ADR-026)

- **Date (UTC) / duration:** 2026-11-16T22:24:13Z / 13.6 s
- **Requested by / task or thread:** Design STUN auto-connect without port forwarding
- **Commit / branch / PR:** 1856a2146579ef56dfce300f4254f1b2f482a7f1 / not recorded
- **Area / components under test:** reach (unit test)
- **Machine:** cloud container

## What was tested and why

setup.sh --relay and --gateway-relays (stub docker, no daemon) including refusals and the overlay render; the existing role and options suites; the shell regex bound check; p2preach keygen and the reach and egress packages; the desktop core (join file reach_relays, issuer with P2P_REACH_NAME) and app model tests.

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 33, failed 0, skipped 0 (tests); exit code 0; duration 13.6 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

bash reach1b.sh from the repository root (text in NOTES)

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-16_222413Z_reach_1856a21`
