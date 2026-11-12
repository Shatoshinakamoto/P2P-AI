# 2026-11-12_024314Z_tool-bundles_29debf4 — govulncheck of the Go gateway with tool bundles

- **Date (UTC) / duration:** 2026-11-12T02:43:14Z / 2.8 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 29debf42b67235892a7bf41835fdb9c6528d0d39 / claude/project-thread-zbymsc
- **Area / components under test:** tool-bundles (scan test)
- **Machine:** cloud container

## What was tested and why

Known Go vulnerabilities reachable from the Go gateway module after adding tool bundles (no new dependency).

## How it was run

cd P2P-AI-Gateways/Go; govulncheck ./... (Go 1.27.4, vulndb fetched live)

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 2.8 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `29debf42b672` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_024314Z_tool-bundles_29debf4`
