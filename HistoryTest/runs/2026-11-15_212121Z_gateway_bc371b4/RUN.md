# 2026-11-15_212121Z_gateway_bc371b4 — Race detector x5 on every new ack/hold/failover test (filter in 211817Z missed three of them)

- **Date (UTC) / duration:** 2026-11-15T21:21:21Z / 40.8 s
- **Requested by / task or thread:** thread: Close enterprise-release gaps (pushed by GPU thread)
- **Commit / branch / PR:** bc371b41873b718e5ec59b55c9249583d066e59d / claude/project-thread-ljozz5
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

The -race filter of 2026-11-15_211817Z_gateway_bc371b4 did not match TestJobForANodeThatDidNotComeBackAfterItsHoldFailsOver, TestNodeThatComesBackAfterEachHoldStaysRouted and TestQueuedCommandIsNotTimedBeforeDelivery. This run covers all tests of node_attach_ack_test.go and failover_wait_test.go.

## How it was run

go test -count=5 -race -v -run 'Test(JobThatASilentNode|JobForANodeThatDidNotComeBack|NodeThatComesBack|QueuedCommandIsNotTimed|NodeAckTimeoutConfig|Failover|RegistrySaturated)' ./internal/gateway

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 50, failed 0, skipped 0 (tests); exit code 0; duration 40.8 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

see command.txt

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_212121Z_gateway_bc371b4`
