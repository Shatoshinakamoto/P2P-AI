# 2026-11-17_125924Z_accounts_d17b0e0 — A2a regression: gateway with pinned homes accepts account tokens (14 checks)

- **Date (UTC) / duration:** 2026-11-17T12:59:24Z / 2.6 s
- **Requested by / task or thread:** Universal accounts thread, phase A2b
- **Commit / branch / PR:** d17b0e0a6fe8dc386121bf2bca0d0939578cd501 / claude/project-thread-xj1lbo
- **Area / components under test:** accounts (e2e test)
- **Machine:** cloud container

## What was tested and why

Check that A2a (pinned GATEWAY_ACCOUNTS_HOMES, no hub) still works after the A2b changes.

## How it was run

python3 scripts/gateway_accounts_e2e.py on 127.0.0.1.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 2.6 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `d17b0e0a6fe8` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_125924Z_accounts_d17b0e0`
