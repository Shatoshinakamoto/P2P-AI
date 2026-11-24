# 2026-11-24_041823Z_gateway-flow_78baa76 — flow package unit tests on the PC (first run)

- **Date (UTC) / duration:** 2026-11-24T04:18:23Z / not recorded
- **Requested by / task or thread:** ADR-035 U5a build thread
- **Commit / branch / PR:** 78baa765 / 636
- **Area / components under test:** gateway-flow (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

First PC run of the new internal/flow package (four flow-file forms, hostile inputs, policy narrowing, presets, conversion).

## How it was run

go test -count=1 -v ./internal/flow/ in P2P-AI-Gateways/Go

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

2 of 9 top-level tests failed; all 55 hostile-input cases and the policy cases passed.

passed 7, failed 2, skipped not counted.

## Failures and analysis

TestFourFormsGiveTheSameFlow and TestConvertRoundTrips: 'instructions: value not allowed' because the path regex refused a leading dot (.p2p-ai/instructions.md). Fixed in ddfbd7fa.

## Verdict: fail

No reason recorded.

## How to reproduce

git checkout 78baa765; cd P2P-AI-Gateways/Go; go test -count=1 -v ./internal/flow/

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/flow-test1.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-24_041823Z_gateway-flow_78baa76`
