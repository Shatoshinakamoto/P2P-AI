# 2026-11-17_032041Z_gateway_5c6ee41 — Go gateway suite with per-model usage history (top_models)

- **Date (UTC) / duration:** 2026-11-17T03:20:41Z / 95.5 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 5c6ee410160aee475d8aabda8747a5a01b0d73f7 / not recorded
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

go vet and go test ./... incl. TestUsageHistoryTopModels and the Redis round trip in TestSharedAdminHistory

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 4, failed 0, skipped 1 (packages); exit code 0; duration 95.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `5c6ee410160a` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_032041Z_gateway_5c6ee41`
