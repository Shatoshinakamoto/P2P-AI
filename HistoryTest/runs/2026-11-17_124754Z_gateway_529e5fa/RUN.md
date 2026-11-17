# 2026-11-17_124754Z_gateway_529e5fa — Go gateway suite after merging main (account tokens) into the key_issuer branch

- **Date (UTC) / duration:** 2026-11-17T12:47:54Z / 99.1 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 529e5fa700125d4be96902eb679058ed2ab9fa53 / PR 573
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

key_issuer role together with main's new universal-account token path in auth()

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 5, failed 0, skipped 0 (packages); exit code 0; duration 99.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `529e5fa70012` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_124754Z_gateway_529e5fa`
