# 2026-11-23_081059Z_reach_7a7b171 — PC r8g: reach harness still hits Windows reserved ports (TCP this time); p2preach relay test too

- **Date (UTC) / duration:** 2026-11-23T08:10:59Z / not recorded
- **Requested by / task or thread:** roadmap rank 4+ thread (r8g)
- **Commit / branch / PR:** 7a7b17129a75ab917c622bae2b320cf0bd76db90 / claude/project-thread-2jylpu
- **Area / components under test:** reach (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

Windows PC re-run of the Go reach and p2preach tests after the harness took UDP first (r8f).

## How it was run

Bundle to 7a7b1712 (SHA-256 ee460b7f... matched), run hidden by run-r8g.cmd: go vet, go test -v ./internal/reach/ ./cmd/p2preach/, and the excluded UDP port ranges.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

62 passed, 3 failed, 2 skipped.

passed 62, failed 3, skipped 2.

## Failures and analysis

TestPunchOffKeepsRelay and TestPunchRefusals: the UDP port the system chose (59814, 59834) was refused for TCP: Windows also reserves TCP blocks, and taking the next numbers stays in the block. TestRelayServeDialEndToEnd (p2preach): no echo within the deadline; the relay command also binds its port on UDP for STUN, and its port came from a TCP-only free-port helper, the same cause. Fixed after this run: both harnesses pick random port numbers in 20000-49151 that bind on both TCP and UDP.

## Verdict: fail

No reason recorded.

## How to reproduce

Copy a git bundle of the branch to the PC and run D:\p2p-ai-ci\run-r8g.cmd (artifact here).

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/run-r8g.cmd`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/r8g-go.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/r8g-bundle-sha.txt`: result file
- `results/r8g-done.txt`: result file
- `results/r8g-excluded-udp.txt`: result file
- `results/r8g-sha.txt`: result file
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_081059Z_reach_7a7b171`
