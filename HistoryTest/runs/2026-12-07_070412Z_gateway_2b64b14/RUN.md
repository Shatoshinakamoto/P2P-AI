# 2026-12-07_070412Z_gateway_2b64b14 — Phase routing P11-5/P11-7: gateway + Go node tests (cloud)

- **Date (UTC) / duration:** 2026-12-07T07:04:12Z / not recorded
- **Requested by / task or thread:** claude
- **Commit / branch / PR:** 2b64b14040aa81160fd27397d77ab96d6ff2e8c2 / p11-phase (local, goes to the P11-5/P11-7 PR after 666)
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

Go node power_mode/draftless_spec validation and caps wire; gateway phase routing (tier-preserving reorder, run last-tool memory), plus regression of ladder index, bonus and run affinity tests and the full gateway package

## How it was run

go test -count=1 -v -run 'Phase|Ladder|Bonus|RunAffinity' ./internal/gateway/; go test -count=1 ./internal/gateway/; go test -count=1 -v ./internal/node/

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

gateway targeted 14 PASS 0 FAIL; full gateway package ok; node package 325 PASS 0 FAIL

passed 339, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Check out the commit, run the commands above from P2P-AI-Gateways/Go and P2P-AI-Nodes/Go

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/gateway-all.log`: log of the run
- `logs/gateway-phase.log`: log of the run
- `logs/node.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_070412Z_gateway_2b64b14`
