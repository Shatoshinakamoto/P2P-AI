# 2026-11-12_115915Z_node-pickup_d8783f5 — Departed nodes leave routing at once: Go gateway and Go node suites

- **Date (UTC) / duration:** 2026-11-12T11:59:15Z / 158.9 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** d8783f564669d618e1cab2dcab334d6e04048fcf / #385
- **Area / components under test:** node-pickup (unit test)
- **Machine:** cloud container

## What was tested and why

The comparison runs found 6 slow 502 answers in layout B: B ran right after layout A's node left the shared gateway, and that node stayed routable for the whole heartbeat timeout (30 s). The gateway now takes a node out of routing when it closes its held heartbeat, and a request waiting for a node's acknowledgement fails over within a second. New tests: TestPeerThatClosesItsHeldHeartbeatLeavesRouting, TestHoldThatEndsNormallyKeepsThePeerRouted, TestWorkQueuedForADepartedPeerFailsOverQuickly (both new failing tests were seen failing without the fix: timed out, and still waiting after 10 s). Plus every existing test of both modules.

## How it was run

projects/input/run_go_suites.sh: Go 1.27.4; go vet for Linux and Windows; go test ./... -race -count=1 for the gateway and the Go node; govulncheck on both.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 8, failed 0, skipped 7 (packages); exit code 0; duration 158.9 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `d8783f564669` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/prebuild_cloud.sh`: test project as it was given to the test
- `projects/input/run_go_suites.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_115915Z_node-pickup_d8783f5`
