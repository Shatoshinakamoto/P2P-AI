# 2026-11-12_064837Z_gateway_1e01729 — Go gateway unit tests with the busy-node fix

- **Date (UTC) / duration:** 2026-11-12T06:48:37Z / 103.8 s
- **Requested by / task or thread:** Close enterprise-release gaps with PC Docker tests
- **Commit / branch / PR:** 1e01729ecaa348b1d4e0450450f14a7a6eaf2315 (plus uncommitted changes) / local/load-test
- **Area / components under test:** gateway (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

All Go gateway packages after the change that stops capacity refusals (resource_exhausted, full command queue, HTTP 429) from counting as node faults and quarantining the node. New tests: TestSchedulerBusyIsNotAFault, TestNodeAttachBusyNodeNotQuarantined, TestNodeAttachBusyNodeFailsOver.

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 4, failed 0, skipped 1 (packages); exit code 0; duration 103.8 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `1e01729ecaa3` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_064837Z_gateway_1e01729`
