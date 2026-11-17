# 2026-11-17_090141Z_accounts_b09f584 — Account service unit and attack tests (race detector)

- **Date (UTC) / duration:** 2026-11-17T09:01:41Z / 21.7 s
- **Requested by / task or thread:** Plan universal accounts across gateways
- **Commit / branch / PR:** b09f5844ede2c1ce41193ce565ee956ca7d3be6a / claude/project-thread-xj1lbo
- **Area / components under test:** accounts (unit test)
- **Machine:** cloud container

## What was tested and why

internal/accounts: config rules, PBKDF2, TOTP (RFC 6238 vector), token forgery/tampering, open redirects, PKCE, code reuse, CSRF, XSS, lockout, refresh rotation and replay, account API, admin, sign-up limits, file permissions.

## How it was run

go test -race -count=1 -v with Go 1.27.4 (the version project images build with).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 12, failed 0, skipped 0 (tests); exit code 0; duration 21.7 s.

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

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_090141Z_accounts_b09f584`
