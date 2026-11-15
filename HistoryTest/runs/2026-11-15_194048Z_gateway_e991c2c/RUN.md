# 2026-11-15_194048Z_gateway_e991c2c — Go gateway suite (go1.27.3) with the failover wait

- **Date (UTC) / duration:** 2026-11-15T19:40:48Z / 99.6 s
- **Requested by / task or thread:** Gateway failover wait after a node fault (enterprise-release thread)
- **Commit / branch / PR:** e991c2c6e04983b68aee99236fdae750961205c0 / local/failover-when-full
- **Area / components under test:** gateway (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

go test ./... on this commit: after a node fault a chat request waits up to 2 s for a node that is only full (failover_wait.go), with four new tests (TestFailoverWaitsForAFullNodeAfterAFault, TestFailoverWaitEndsWithARetryable503, TestFailoverDoesNotWaitWithoutAFullNode, TestRegistrySaturated).

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 4, failed 0, skipped 1 (packages); exit code 0; duration 99.6 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `e991c2c6e049` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_194048Z_gateway_e991c2c`
