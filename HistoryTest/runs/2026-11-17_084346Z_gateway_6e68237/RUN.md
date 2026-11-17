# 2026-11-17_084346Z_gateway_6e68237 — Go gateway vet + full race test suite with MCP exec sessions

- **Date (UTC) / duration:** 2026-11-17T08:43:46Z / 158.0 s
- **Requested by / task or thread:** Let models use sandbox tools (T4)
- **Commit / branch / PR:** 6e682370cf1622e388c6f02f557f64646f56936d (plus uncommitted changes) / claude/project-thread-1qh5rx
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

MCP exec sessions (GATEWAY_MCP_EXEC): sandbox tools in ?access=exec sessions with per-call approvals; new tests TestMCPExec* plus the whole gateway package for regressions.

## How it was run

go vet ./... && go test ./... -race -count=1 in P2P-AI-Gateways/Go (Go 1.26.0 toolchain, cloud container)

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 4, failed 0, skipped 0 (packages); exit code 0; duration 158.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `6e682370cf16` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_084346Z_gateway_6e68237`
