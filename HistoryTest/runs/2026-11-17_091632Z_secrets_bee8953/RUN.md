# 2026-11-17_091632Z_secrets_bee8953 — gitleaks 8.30.1 full-history scan with .gitleaksignore

- **Date (UTC) / duration:** 2026-11-17T09:16:32Z / 6.9 s
- **Requested by / task or thread:** Finish housekeeping and leftover work
- **Commit / branch / PR:** bee89530dcc39d515c415935b6848facaf4af4c0 / not recorded
- **Area / components under test:** secrets (scan test)
- **Machine:** cloud container

## What was tested and why

Whole git history after the .env rotation; the five rotated values are ignored by fingerprint

## How it was run

gitleaks git --redact -c .gitleaks.toml . (binary checksum verified)

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 1; duration 6.9 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 1.

## How to reproduce

Check out commit `bee89530dcc3` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_091632Z_secrets_bee8953`
