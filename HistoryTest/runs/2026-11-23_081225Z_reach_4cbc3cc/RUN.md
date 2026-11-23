# 2026-11-23_081225Z_reach_4cbc3cc — PC r8h: Go reach and p2preach tests pass on Windows (TCP path RTT fix and port harness fixes)

- **Date (UTC) / duration:** 2026-11-23T08:12:25Z / not recorded
- **Requested by / task or thread:** roadmap rank 4+ thread (r8h)
- **Commit / branch / PR:** 4cbc3cc73dd71a4f5a1daa6c424482362b12b254 / claude/project-thread-2jylpu
- **Area / components under test:** reach (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

Windows PC check that the reach phase 5b TCP path round trip fix (from r8d) and the test harness port fixes (from r8e to r8g) hold, while this PC reserves blocks of UDP and TCP ports (Hyper-V excluded ranges).

## How it was run

Bundle to 4cbc3cc7 (SHA-256 ab5c8f32... matched), run hidden by run-r8h.cmd: go vet, go test -count=1 -v ./internal/reach/ ./cmd/p2preach/; excluded UDP ranges recorded.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

vet clean; internal/reach ok (25 s); cmd/p2preach ok (10 s); 65 passed, 0 failed, 2 skipped (Python interop needs P2P_PY_DIALER; the root check skips on Windows).

passed 65, failed 0, skipped 2.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Copy a git bundle of the branch to the PC and run D:\p2p-ai-ci\run-r8h.cmd (artifact here).

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/run-r8h.cmd`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/r8h-go.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/r8h-bundle-sha.txt`: result file
- `results/r8h-done.txt`: result file
- `results/r8h-excluded-udp.txt`: result file
- `results/r8h-sha.txt`: result file
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_081225Z_reach_4cbc3cc`
