# 2026-11-12_091728Z_decentralized-web_9ec9820 — Phone check with sign-up and the Account page

- **Date (UTC) / duration:** 2026-11-12T09:17:28Z / 3.7 s
- **Requested by / task or thread:** Add opt-in gateway and node discovery
- **Commit / branch / PR:** 9ec9820bd90afc1b7b6fa3fe48f964746007de39 / not recorded
- **Area / components under test:** decentralized-web (e2e test)
- **Machine:** cloud container

## What was tested and why

phone-check.mjs at 390x844 against a real gateway with DGW_ACCOUNTS=on and open sign-up: sign-in screen, admin flow incl. Accounts card, a new person signs up, chats and opens More > Account, password never stored, sign out

## How it was run

node decentralized/web/scripts/phone-check.mjs <tmp dir>

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 3.7 s.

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

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_091728Z_decentralized-web_9ec9820`
