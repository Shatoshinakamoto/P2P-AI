# 2026-11-24_052420Z_gateway-copies_36b009b — full gateway module with one copy per kind (U1b), cloud

- **Date (UTC) / duration:** 2026-11-24T05:24:20Z / not recorded
- **Requested by / task or thread:** ADR-035 U1b build thread
- **Commit / branch / PR:** 36b009bd / 636
- **Area / components under test:** gateway-copies (unit test)
- **Machine:** cloud container

## What was tested and why

U1b: default and Windows node copies side by side (slots, deltas, tool locks per kind; os on sync, delta, tools; GET .../copies; delete drops both). TestWindowsCopyOnRequest rewritten for the new rule, plus the whole module.

## How it was run

go test -count=1 ./... in P2P-AI-Gateways/Go (working tree = this commit plus the U1b change committed next); GOOS=windows go vet ./internal/gateway/.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

All 6 tested packages ok; Windows vet clean. A first targeted run failed 2 Windows copy tests that assumed one moving copy per project (TestWindowsCopyOnRequest, TestWindowsOnlyToolsOnWindowsCopy read the old slot); both were updated to the new rule and pass.

passed 6, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

cd P2P-AI-Gateways/Go; go test -count=1 ./...

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/gw-full3.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-24_052420Z_gateway-copies_36b009b`
