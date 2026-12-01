# 2026-12-01_031011Z_p4-cloud_69a4244 — ADR-037 P4 auto-join and public-network switch: cloud unit checks

- **Date (UTC) / duration:** 2026-12-01T03:10:11Z / not recorded
- **Requested by / task or thread:** ADR-037 P4 desktop config + gateway sandbox thread
- **Commit / branch / PR:** 69a4244e / claude/project-thread-1nk409
- **Area / components under test:** p4-cloud (unit test)
- **Machine:** cloud container

## What was tested and why

ADR-037 P4: signed advert tls_pin_sha256, Go node pin_only and --join-pick, gateway probe on node port and DISCOVERY_TLS_PIN, volunteer setup --join auto/--want-sandbox/--directories/--open-enrollment, desktop options and Find again.

## How it was run

Ran p4-cloud.sh in the cloud container: protocol tests, go test for node and gateway, Python setup/entrypoint/options harnesses, desktop core cargo tests, app npm test and tsc.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

protocol 16/16; Go node and gateway suites ok; entrypoint 26, join 11, gateway_sandbox 13, options 20, roles 24, reach 17, regex bounds 3, setup_images 16 OK; bundle list current; desktop core ok; app 25/25, tsc ok.

passed not counted, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

bash p4-cloud-script (in artifacts) from the repo root at commit 69a4244e

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/p4-cloud-script.txt`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/p4-cloud.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-01_031011Z_p4-cloud_69a4244`
