# 2026-11-12_112920Z_node-pickup_47942a3 — Instant job pickup: Go gateway and Go node suites

- **Date (UTC) / duration:** 2026-11-12T11:29:20Z / 187.7 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 47942a36a0f57a8e588d2457b096ff3c6e4baa5f / claude/project-thread-zbymsc
- **Area / components under test:** node-pickup (unit test)
- **Machine:** cloud container

## What was tested and why

Pheonix chose instant pickup (2026-11-12). Checks the held heartbeat in the gateway (TestHeldHeartbeatReturnsWhenWorkIsQueued, ...EndsAfterWaitMs, ...AnsweredAtOnceWhenWorkIsWaiting, TestHeartbeatWithoutWaitMsIsNotHeld, TestHeldHeartbeatEndsWhenTheGatewayStops, TestOnlyOneHeldHeartbeatPerPeer, TestHoldFor) and in the Go node (TestRunAsksForHoldAndSkipsTheSleep, TestRunSleepsWhenTheGatewayDoesNotHold, TestRunDoesNotSpinOnAnEarlyHeldAnswer, TestCycleNeverAsksForHold, TestShutdownCutsAHeldHeartbeatShort, TestWaitMs), plus every existing test of both modules.

## How it was run

projects/input/run_go_suites.sh: Go 1.27.4; go vet for Linux and Windows; go test ./... -race -count=1 for the gateway and the Go node; govulncheck on both.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 8, failed 0, skipped 7 (packages); exit code 0; duration 187.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `47942a36a0f5` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/prebuild_cloud.sh`: test project as it was given to the test
- `projects/input/run_go_suites.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_112920Z_node-pickup_47942a3`
