# 2026-12-07_073506Z_gateway_b4d3f44 — PR 669 after merging main b4d9557c: full gateway package + Go node package (cloud)

- **Date (UTC) / duration:** 2026-12-07T07:35:06Z / not recorded
- **Requested by / task or thread:** claude
- **Commit / branch / PR:** b4d3f44a4cbaffa0cb86f66f4c9f5737b288f6c9 / PR 669
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

Phase routing P11-5/P11-7 re-tested on current main before merge

## How it was run

go vet + go test -count=1 ./internal/gateway/; go test -count=1 ./internal/node/

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

gateway ok 131.95s; node ok 44.69s

passed 2, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Run the commands above at this commit

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/m669-gw.log`: log of the run
- `logs/m669-node.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_073506Z_gateway_b4d3f44`
