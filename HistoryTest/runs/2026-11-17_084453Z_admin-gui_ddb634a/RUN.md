# 2026-11-17_084453Z_admin-gui_ddb634a — Admin GUI pass B/C/D in the cloud: two Go gateways on real Redis, allow-list, 390 px Chromium

- **Date (UTC) / duration:** 2026-11-17T08:44:53Z / 48.7 s
- **Requested by / task or thread:** Run admin checks, soak and real-model tests
- **Commit / branch / PR:** ddb634aafba3945109be458d39ee37e4f8b6cf28 / not recorded
- **Area / components under test:** admin-gui (e2e test)
- **Machine:** cloud container

## What was tested and why

Checklist batch5 sections B (two Go gateways sharing a real redis-server: audit, usage history, job list, key TTLs, outage fallback, history file reload), C (GATEWAY_ADMIN_ALLOW_CIDRS on the real Go binary) and D (admin page at 390 px for the Go gateway with replicas and the Python gateway's shared page) on Linux, before the Windows PC run.

## How it was run

scripts/admin_replicas_e2e.py --redis server --browser --python

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 48.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `ddb634aafba3` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_084453Z_admin-gui_ddb634a`
