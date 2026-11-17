# 2026-11-17_090202Z_accounts_b09f584 — Account service smoke test of the real binary

- **Date (UTC) / duration:** 2026-11-17T09:02:02Z / 12.3 s
- **Requested by / task or thread:** Plan universal accounts across gateways
- **Commit / branch / PR:** b09f5844ede2c1ce41193ce565ee956ca7d3be6a / claude/project-thread-xj1lbo
- **Area / components under test:** accounts (e2e test)
- **Machine:** cloud container

## What was tested and why

Builds cmd/p2p-accounts and drives the full desktop-app sign-in path over HTTP on loopback, with 600,000 PBKDF2 iterations and an independent Ed25519 signature check.

## How it was run

python3 scripts/account_service_smoke.py (Go 1.27.4, Python cryptography 50.0.1).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 12.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `b09f5844ede2` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_090202Z_accounts_b09f584`
