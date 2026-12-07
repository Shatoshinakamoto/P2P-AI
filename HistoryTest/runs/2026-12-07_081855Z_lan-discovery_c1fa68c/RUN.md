# 2026-12-07_081855Z_lan-discovery_c1fa68c — lan-discovery

- **Date (UTC) / duration:** 2026-12-07T08:18:55Z / 205.3 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** c1fa68ce67fa7e3913f1c67a78b83b1a61a694e8 / claude/project-thread-1k8n99
- **Area / components under test:** lan-discovery (integration test)
- **Machine:** cloud container

## What was tested and why

LAN discovery (ADR-026 option B): lanfind mDNS subset, Go node discovery_lan (find, verify signature and pin, join over loopback; forged answers refused), Go gateway GATEWAY_DISCOVERY_LAN (settings, advert route, answer), plus the whole node and gateway packages for regressions

## How it was run

bash run-lan.sh from the repository root

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 15, failed 0, skipped 0 (tests); exit code 0; duration 205.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `c1fa68ce67fa` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/run-lan.sh`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_081855Z_lan-discovery_c1fa68c`
