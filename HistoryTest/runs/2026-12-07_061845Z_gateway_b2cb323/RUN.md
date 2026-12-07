# 2026-12-07_061845Z_gateway_b2cb323 — PC local-ci test-all on main b2cb323: 4 Go failures on Windows (baseline for the fix)

- **Date (UTC) / duration:** 2026-12-07T06:18:45Z / not recorded
- **Requested by / task or thread:** Fix main's failing gateway tests
- **Commit / branch / PR:** b2cb32300484 / not recorded
- **Area / components under test:** gateway (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

local-ci test-all on P2P-AI main b2cb3230 (Windows PC)

## How it was run

scripts/local_ci.py scheduled pass, check test-all

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:/p2p-ai-ci/local-ci/runs/2026-12-07_061845Z_Shatoshinakamoto__P2P-AI_b2cb32300484/test-all.log (excerpt)` on 2026-12-07T06:59:37Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 0, failed 4, skipped not counted.

## Failures and analysis

TestOperatorVector (fixture checked out CRLF by core.autocrlf=true); TestEngineShadowRoutesAsOffAndTracesCountsOnly, TestBoardsLocalEditsAndShapes, TestRoutingPresetsStoreListGetDeleteAndPersist (POSIX 0600 check on Windows; shadow trace handle never closed)

## Verdict: fail

No reason recorded.

## How to reproduce

Check out commit `b2cb32300484` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/test-all-go-excerpt.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_061845Z_gateway_b2cb323`
