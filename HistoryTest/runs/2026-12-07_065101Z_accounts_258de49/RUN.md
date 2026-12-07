# 2026-12-07_065101Z_accounts_258de49 — operate scope needs a multi-factor sign-in (passkey or password+TOTP)

- **Date (UTC) / duration:** 2026-12-07T06:51:01Z / 1.3 s
- **Requested by / task or thread:** thread: Restructure P2P-AI network for NEXUS nodes
- **Commit / branch / PR:** 258de4935fb69257b23a37d144d317c72df316b2 (plus uncommitted changes) / not recorded
- **Area / components under test:** accounts (unit test)
- **Machine:** cloud container

## What was tested and why

Accounts: password-only sign-in asking for operate refused (403, audited); plain sign-in unaffected; password+TOTP gets operate. go vet + full accounts suite.

## How it was run

go vet + go test ./internal/accounts/

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 25, failed 0, skipped 0 (tests); exit code 0; duration 1.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cd P2P-AI-Gateways/Go && go vet ./internal/accounts/ && go test -count=1 -v ./internal/accounts/

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_065101Z_accounts_258de49`
