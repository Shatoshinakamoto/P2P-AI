# 2026-11-17_091321Z_web_36a3944 — Web unit tests with GATEWAY_KEY_ISSUER_KEY

- **Date (UTC) / duration:** 2026-11-17T09:13:21Z / 23.8 s
- **Requested by / task or thread:** Sweep open security to-dos
- **Commit / branch / PR:** 36a39446210b9b37933a5ed8dceb6a0f0e962825 / claude/project-thread-1x3ij1
- **Area / components under test:** web (unit test)
- **Machine:** cloud container

## What was tested and why

Per-user gateway keys issued and revoked with a key_issuer key and no admin key; the narrower key preferred when both are set. The new test found that the revocation sweep still required the admin key (fixed in the same commit).

## How it was run

npx vitest run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 23.8 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `36a39446210b` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_091321Z_web_36a3944`
