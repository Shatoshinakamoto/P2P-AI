# 2026-11-17_091705Z_accounts_babbfc1 — Real Go gateway accepts tokens from the real account service

- **Date (UTC) / duration:** 2026-11-17T09:17:05Z / 9.1 s
- **Requested by / task or thread:** Plan universal accounts across gateways
- **Commit / branch / PR:** babbfc1340728b866685f65d899a701c1c1922f5 / claude/project-thread-xj1lbo
- **Area / components under test:** accounts (e2e test)
- **Machine:** cloud container

## What was tested and why

IDE-style sign-in at p2p-accounts, then models, chat (fake model node), usage, admin refusal, tampered and foreign-audience tokens, scope check, accounts off, default GATEWAY_ID refused.

## How it was run

python3 scripts/gateway_accounts_e2e.py (Go 1.27.4).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 9.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `babbfc134072` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_091705Z_accounts_babbfc1`
