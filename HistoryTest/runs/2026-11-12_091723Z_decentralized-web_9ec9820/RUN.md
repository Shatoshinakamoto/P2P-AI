# 2026-11-12_091723Z_decentralized-web_9ec9820 — Web app tests with accounts

- **Date (UTC) / duration:** 2026-11-12T09:17:23Z / 4.6 s
- **Requested by / task or thread:** Add opt-in gateway and node discovery
- **Commit / branch / PR:** 9ec9820bd90afc1b7b6fa3fe48f964746007de39 / not recorded
- **Area / components under test:** decentralized-web (unit test)
- **Machine:** cloud container

## What was tested and why

decentralized/web vitest: email sign-in (only the session token stored, password never in storage or URL), authenticator code step, sign-up only when open, sign-out ends the session, Account page, operator Accounts card (one-time password shown once)

## How it was run

tsc --noEmit and vitest run in decentralized/web

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 4.6 s.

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

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_091723Z_decentralized-web_9ec9820`
