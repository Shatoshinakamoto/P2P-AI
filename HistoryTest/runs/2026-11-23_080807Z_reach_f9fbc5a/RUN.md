# 2026-11-23_080807Z_reach_f9fbc5a — PC r8f: reach TCP path RTT fix confirmed; 2 punch tests still hit Windows reserved UDP ports

- **Date (UTC) / duration:** 2026-11-23T08:08:07Z / not recorded
- **Requested by / task or thread:** roadmap rank 4+ thread (r8f)
- **Commit / branch / PR:** f9fbc5a4f315ea26d7679c118642b2e9006e18ac / claude/project-thread-2jylpu
- **Area / components under test:** reach (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

Windows PC re-run of the Go reach and p2preach tests after the TCP path RTT fix (r8d) and the first harness port retry (r8e).

## How it was run

Bundle to f9fbc5a4 (SHA-256 c6a3db21... matched), run hidden by run-r8f.cmd: go vet, go test -v ./internal/reach/ ./cmd/p2preach/, and netsh interface ipv4 show excludedportrange protocol=udp.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

TestPunchTCPPathWhenUDPBlocked passes (the RTT fix holds on Windows). 63 passed, 2 failed, 2 skipped; p2preach ok.

passed 63, failed 2, skipped 2.

## Failures and analysis

TestPunchOffKeepsRelay and TestPunchRefusals: binding UDP on the relay's TCP port number (53741, 53749) was refused. The excluded UDP ranges on this PC cover about 1300 ports from 52814 to 54041 in blocks, so 8 consecutive retries landed in the same block. Fixed after this run: the harness binds UDP first (the system hands out only allowed UDP ports) and then the relay's TCP listener on the same number.

## Verdict: partial

No reason recorded.

## How to reproduce

Copy a git bundle of the branch to the PC and run D:\p2p-ai-ci\run-r8f.cmd (artifact here).

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/run-r8f.cmd`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/r8f-go.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/r8f-bundle-sha.txt`: result file
- `results/r8f-done.txt`: result file
- `results/r8f-excluded-udp.txt`: result file
- `results/r8f-sha.txt`: result file
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_080807Z_reach_f9fbc5a`
