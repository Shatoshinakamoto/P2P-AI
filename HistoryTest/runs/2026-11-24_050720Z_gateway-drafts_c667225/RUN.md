# 2026-11-24_050720Z_gateway-drafts_c667225 — full gateway module, cloud, before the fix (reproduces the PC local-ci test-all failure)

- **Date (UTC) / duration:** 2026-11-24T05:07:20Z / not recorded
- **Requested by / task or thread:** ADR-035 build thread
- **Commit / branch / PR:** c6672258 / 636
- **Area / components under test:** gateway-drafts (unit test)
- **Machine:** cloud container

## What was tested and why

Reproduce the PC local-ci/test-all failure on c6672258 (PC log not reachable: PC offline).

## How it was run

go test -count=1 ./... in P2P-AI-Gateways/Go, after correcting one draft test's expected status (429 -> 409).

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

5 packages ok, internal/gateway failed in TestConfigSchemaMatchesConfig: the 7 new GATEWAY_FLOW_* settings were missing from the admin config schema. Earlier the same session TestDraftLimitsTamperAndPersistence failed because it expected 429 where the gateway returns 409 limit_reached.

passed 5, failed 1, skipped not counted.

## Failures and analysis

TestConfigSchemaMatchesConfig; TestDraftLimitsTamperAndPersistence (test expectation)

## Verdict: fail

No reason recorded.

## How to reproduce

cd P2P-AI-Gateways/Go; go test -count=1 ./...

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/gw-full.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-24_050720Z_gateway-drafts_c667225`
