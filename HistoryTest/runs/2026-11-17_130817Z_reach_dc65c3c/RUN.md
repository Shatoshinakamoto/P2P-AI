# 2026-11-17_130817Z_reach_dc65c3c — Python node direct QUIC path: Go interop test, Go reach package, Python suites with and without aioquic

- **Date (UTC) / duration:** 2026-11-17T13:08:17Z / 227.7 s
- **Requested by / task or thread:** NAT traversal thread, phase 2b part 2
- **Commit / branch / PR:** dc65c3cb995a5f0cf1eae2eb1960d93df3ea5012 / claude/project-thread-vldxj2
- **Area / components under test:** reach (integration test)
- **Machine:** cloud container

## What was tested and why

reach_quic.py (punch through both NATs with aioquic 1.8.0) and the reach.py changes: the Go interop test TestPythonDialerInterop (real Go relay and gateway agent in-process, Python dialer as a subprocess: relay first, then 3 of 3 over QUIC), the whole Go reach package with -race, gofmt and vet, the Python reach tests with aioquic (venv) and the whole Python node suite without aioquic (system Python: the relay-only fallback).

## How it was run

GOTOOLCHAIN=go1.27.4; P2P_REACH_TEST_ALLOW_ROOT=1 and loopback candidates are TEST ONLY; venv with deploy/requirements/node-punch.txt versions (aioquic 1.8.0, cryptography 50.0.2); P2PREACH_BIN for the part 1 interop test.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 1, failed 0, skipped 0 (tests); exit code 0; duration 227.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `dc65c3cb995a` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_130817Z_reach_dc65c3c`
