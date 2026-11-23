# 2026-11-23_070109Z_node-go_0c8451e — PC run 1 of reach phase 4b (TLS-over-TCP direct path): Go tests, desktop connectivity tests, punch NAT e2e

- **Date (UTC) / duration:** 2026-11-23T07:01:09Z / not recorded
- **Requested by / task or thread:** roadmap rank 8 thread
- **Commit / branch / PR:** 0c8451e0 / claude/project-thread-2jylpu
- **Area / components under test:** node-go (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

Phase 4b adds a TLS 1.3 over TCP direct path next to QUIC and a TCP router mapping. This run checks the Go reach and p2preach tests on Windows, the desktop connectivity parser tests, and all 8 punch_nat_e2e.py scenarios (with the new portmap-tcp) on Docker Desktop.

## How it was run

Windows PC, hidden cmd window (run-r8a.cmd): clone of claude/project-thread-2jylpu at b5f07f52 plus the unpushed commits up to 0c8451e0 from a git bundle (SHA-256 checked). go vet and go test -count=1 -v ./internal/reach/ ./cmd/p2preach/; cargo test --lib connectivity in P2P-AI-Desktop/core; python scripts/punch_nat_e2e.py --scenario all.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Go: vet clean, 57 tests passed, reach and p2preach ok. Punch e2e: 110 of 112 checks passed. Desktop: cargo test did not build (ring needs gcc, which was not on the run script's PATH), so no desktop tests ran.

passed 167, failed 2, skipped not counted.

## Failures and analysis

1) [symmetric] an address leaked into the dialer log: the TCP side's punch error carried 'dial tcp <addr>: i/o timeout' (CWE-532). Fixed in d98fd6ea: tcpFirst returns a fixed error. 2) [portmap-tcp] p2preach dial logged path=relay for a TLS-over-TCP connection, so the check could not see the TCP path. Fixed in d98fd6ea: the path log uses the DirectPath() interface. 3) Desktop: build environment failure, not a code failure; the next run adds C:\msys64\mingw64\bin to PATH. All three are re-checked in PC run r8c.

## Verdict: fail

No reason recorded.

## How to reproduce

Run run-r8a.cmd on a Windows PC with Go, Docker Desktop, Python and Rust (and msys2 gcc on PATH).

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/r8a-bundle-sha.txt`: log of the run
- `logs/r8a-desktop.log`: log of the run
- `logs/r8a-go.log`: log of the run
- `logs/r8a-punch.log`: log of the run
- `logs/r8a-sha.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_070109Z_node-go_0c8451e`
