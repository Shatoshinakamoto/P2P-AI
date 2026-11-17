# 2026-11-17_194116Z_accounts_76ed3dd — Account service unit and attack tests with passkeys, race detector, 30 s CBOR fuzz

- **Date (UTC) / duration:** 2026-11-17T19:41:16Z / 61.6 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 76ed3dded692fd8fa55cf3c41ee48b9faf3f1811 / claude/project-thread-1x3ij1
- **Area / components under test:** accounts (unit test)
- **Machine:** cloud container

## What was tested and why

internal/accounts with passkey sign-in: software authenticator (ES256, Ed25519), phishing origin, other RP ID, replay, no UV, cloned counter, user handle, weak RSA, off-curve point, CSRF, duplicate credential, damaged state, hostile CBOR

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 21, failed 0, skipped 0 (tests); exit code 0; duration 61.6 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `76ed3dded692` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_194116Z_accounts_76ed3dd`
