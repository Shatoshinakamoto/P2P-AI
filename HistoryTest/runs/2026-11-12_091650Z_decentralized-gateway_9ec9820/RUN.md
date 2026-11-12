# 2026-11-12_091650Z_decentralized-gateway_9ec9820 — Gateway tests with email and password accounts

- **Date (UTC) / duration:** 2026-11-12T09:16:50Z / 32.7 s
- **Requested by / task or thread:** Add opt-in gateway and node discovery
- **Commit / branch / PR:** 9ec9820bd90afc1b7b6fa3fe48f964746007de39 / not recorded
- **Area / components under test:** decentralized-gateway (unit test)
- **Machine:** cloud container

## What was tested and why

decentralized/gateway node:test suite incl. 7 account tests: input rules and settings, sign-up gate, per-IP and total limits, generic sign-in error, lockout, idle and absolute session expiry, revocation on password change, disable and delete, TOTP with replay refusal, accounts file 0600 and fail-closed loading, gateway flow (session = user key, never admin; API key not an account; operator routes audited)

## How it was run

npm test in decentralized/gateway (tsc then node --test)

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 60, failed 0, skipped 0 (packages); exit code 0; duration 32.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `9ec9820bd90a` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_091650Z_decentralized-gateway_9ec9820`
