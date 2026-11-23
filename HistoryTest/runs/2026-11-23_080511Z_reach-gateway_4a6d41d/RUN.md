# 2026-11-23_080511Z_reach-gateway_4a6d41d — PC r8e: gateway 9c credits and terms pass; reach punch tests blocked by Windows reserved UDP ports

- **Date (UTC) / duration:** 2026-11-23T08:05:11Z / not recorded
- **Requested by / task or thread:** roadmap rank 4+ thread (r8e)
- **Commit / branch / PR:** 4a6d41d001f5ed3f5652c8a21710658ef6dacb4d / claude/project-thread-2jylpu
- **Area / components under test:** reach-gateway (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

Re-check on the Windows PC after the TCP path RTT fix (r8d), and the new gateway rank 9c tests (credits, terms version, enrollment limits).

## How it was run

Bundle to 4a6d41d0 (SHA-256 52104ce7... matched on both sides), cloned to D:\p2p-ai-ci\r8e, run hidden by run-r8e.cmd: go vet + go test -v ./internal/reach/ ./cmd/p2preach/; go test ./internal/gateway/; go test -v -run 'Credit|Contributor|EnrollLimiter|OpenEnrollment|NodeApproval|ConfigSchema'.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Gateway package ok (204 s). Selected gateway tests 23/23, including all 7 credits and terms tests and both enrollment limit tests. Reach: 60 passed, 5 failed, 2 skipped; p2preach passed.

passed 84, failed 5, skipped 2.

## Failures and analysis

The 5 reach failures (TestPunchTCPPathWhenUDPBlocked, TestPunchTCPOffStaysQUIC, TestPunchUpgradesToQUIC, TestPunchOffKeepsRelay, TestPunchRefusals) all failed in the test harness before any product code ran: binding UDP on the relay's port number (538xx) gave 'An attempt was made to access a socket in a way forbidden by its access permissions', which is Windows refusing a port in a reserved (excluded) range. The same tests passed in r8d an hour earlier on other ports. So the RTT fix is not confirmed by this run. Fixed in the harness after this run: punchHarness tries a new relay port up to 8 times. Re-run r8f to follow.

## Verdict: fail

No reason recorded.

## How to reproduce

Copy a git bundle of the branch to the PC and run D:\p2p-ai-ci\run-r8e.cmd (artifact here).

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/run-r8e.cmd`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/r8e-credits.log`: log of the run
- `logs/r8e-gateway.log`: log of the run
- `logs/r8e-go.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/r8e-bundle-sha.txt`: result file
- `results/r8e-done.txt`: result file
- `results/r8e-sha.txt`: result file
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_080511Z_reach-gateway_4a6d41d`
