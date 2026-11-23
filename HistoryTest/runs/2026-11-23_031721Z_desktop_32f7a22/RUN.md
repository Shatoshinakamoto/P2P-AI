# 2026-11-23_031721Z_desktop_32f7a22 — Desktop account sign-in live test against the real p2p-accounts (re-run, variable set)

- **Date (UTC) / duration:** 2026-11-23T03:17:21Z / 2.2 s
- **Requested by / task or thread:** P2P-AI rank 4 A3 desktop sign-in
- **Commit / branch / PR:** 32f7a22455f9962283a836495732aae33210846a / claude/project-thread-2jylpu
- **Area / components under test:** desktop (integration test)
- **Machine:** cloud container

## What was tested and why

tests/account_live.rs: the app's native loopback PKCE flow against a freshly built cmd/p2p-accounts on 127.0.0.1: one-time password, profile, gateway token refused until the password changes, password change, rotation stored, cache, --accounts-homes value, restore from the store, sessions list and End, forged callback ignored, Cancel, sign-out revokes the latest token.

## How it was run

env P2P_LIVE_ACCOUNTS=1 GOTOOLCHAIN=go1.27.4 cargo test --test account_live -- --ignored --nocapture; a memory store stands in for the OS keychain

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 2.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `32f7a22455f9` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_031721Z_desktop_32f7a22`
