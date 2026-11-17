# 2026-11-17_020245Z_gateway_c226d6f — Go gateway suite with the admin-wide agent run list (GET /v1/admin/agents/runs)

- **Date (UTC) / duration:** 2026-11-17T02:02:45Z / 100.1 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** c226d6f24ef7322f5bc688412dfd5c1fdacd341c / not recorded
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

Every Go gateway package after adding GET /v1/admin/agents/runs (admin only, no results or arguments, limit 1 to 1000, 404 when agent runs are off), including TestAdminAgentRunsList.

## How it was run

go vet ./... and go test ./... in P2P-AI-Gateways/Go

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 4, failed 0, skipped 1 (packages); exit code 0; duration 100.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `c226d6f24ef7` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_020245Z_gateway_c226d6f`
