# 2026-11-24_044111Z_gateway-flow_4e0012f — flow routes (U5b) and flow package, cloud container run

- **Date (UTC) / duration:** 2026-11-24T04:41:11Z / not recorded
- **Requested by / task or thread:** ADR-035 U5b build thread
- **Commit / branch / PR:** 4e0012f9833564c7f856a917a12469d84af9e4af / 636
- **Area / components under test:** gateway-flow (unit test)
- **Machine:** cloud container

## What was tested and why

New flow route tests (read main only, ambiguous, named flows, instructions, secrets, validate/convert with line numbers, owner settings narrowing, fail-closed config) plus the flow package after adding YAML line tracking.

## How it was run

go test -count=1 -v -run TestFlow ./internal/gateway/ and go test -count=1 -v ./internal/flow/ in the cloud container (the PC was offline). The PC run of the full packages is still owed.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

All passed.

passed 14, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

cd P2P-AI-Gateways/Go; go test -count=1 -v -run TestFlow ./internal/gateway/; go test -count=1 -v ./internal/flow/

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/flow-routes.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-24_044111Z_gateway-flow_4e0012f`
