# 2026-12-07_095725Z_gateway-connectors_7e7595e — CN2 connector tests (MCP client, settings, runs) + approvals/missions/schema

- **Date (UTC) / duration:** 2026-12-07T09:57:25Z / 5.4 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 7e7595e09a0a02fbaa6f22f90d0623ec5b89ec1d / not recorded
- **Area / components under test:** gateway-connectors (unit test)
- **Machine:** cloud container

## What was tested and why

Connector tools in agent runs: MCP client, tool list, settings route, run request checks, approvals, trust floor, call cap; plus existing approval, missions guard and config schema tests

## How it was run

go test -count=1 -v -run 'TestConnector|TestSSEFind|TestAgentRunApproval|TestConfigSchemaMatchesConfig|TestMissions' ./internal/gateway/

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 33, failed 0, skipped 0 (tests); exit code 0; duration 5.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `7e7595e09a0a` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_095725Z_gateway-connectors_7e7595e`
