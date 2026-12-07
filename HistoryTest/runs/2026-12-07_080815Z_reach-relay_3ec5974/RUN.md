# 2026-12-07_080815Z_reach-relay_3ec5974 — reach-relay

- **Date (UTC) / duration:** 2026-12-07T08:08:15Z / 93.4 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 3ec597447f339a7addf7da51d759782554db150d / claude/project-thread-1k8n99
- **Area / components under test:** reach-relay (integration test)
- **Machine:** cloud container

## What was tested and why

Volunteer relays (ADR-026 option A): pinned self-signed relay URLs, p2preach relay --self-signed, gateway relay offer, setup.sh --offer-relay refusals, desktop join/connectivity parsing and the Connectivity page's Relay you offer panel

## How it was run

bash run-relay.sh from the repository root

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 5, failed 0, skipped 0 (tests); exit code 0; duration 93.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `3ec597447f33` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/run-relay.sh`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 2 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_080815Z_reach-relay_3ec5974`
