# 2026-11-24_042018Z_gateway-flow_ddfbd7f — flow package: re-run of the 2 failed tests after the fix

- **Date (UTC) / duration:** 2026-11-24T04:20:18Z / not recorded
- **Requested by / task or thread:** ADR-035 U5a build thread
- **Commit / branch / PR:** ddfbd7fa / 636
- **Area / components under test:** gateway-flow (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

Re-run of only the 2 tests that failed in the previous run, after allowing dot folders in the instructions path.

## How it was run

go test -count=1 -v -run 'TestFourFormsGiveTheSameFlow|TestConvertRoundTrips' ./internal/flow/

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Both passed.

passed 2, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

git checkout ddfbd7fa; cd P2P-AI-Gateways/Go; go test -count=1 -v -run 'TestFourFormsGiveTheSameFlow|TestConvertRoundTrips' ./internal/flow/

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/flow-test2.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-24_042018Z_gateway-flow_ddfbd7f`
