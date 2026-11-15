# 2026-11-15_212802Z_gateway_ab99d2e — Go gateway suite (go1.27.3) with hasModel 'none' for attached nodes

- **Date (UTC) / duration:** 2026-11-15T21:28:02Z / 113.9 s
- **Requested by / task or thread:** Attached nodes with nothing loaded (enterprise-release thread)
- **Commit / branch / PR:** ab99d2e52ec754aaba8a547d1be0693a79499230 / local/attached-empty-models
- **Area / components under test:** gateway (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

go test ./... on this commit: an attached node that reports nothing loaded serves no model (node_attach_unloaded_test.go, 2 tests).

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 4, failed 0, skipped 1 (packages); exit code 0; duration 113.9 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `ab99d2e52ec7` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_212802Z_gateway_ab99d2e`
