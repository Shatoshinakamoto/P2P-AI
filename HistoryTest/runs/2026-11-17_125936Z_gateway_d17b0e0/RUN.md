# 2026-11-17_125936Z_gateway_d17b0e0 — go vet and govulncheck v1.9.0 on the Go module after A2b

- **Date (UTC) / duration:** 2026-11-17T12:59:36Z / 4.5 s
- **Requested by / task or thread:** Universal accounts thread, phase A2b
- **Commit / branch / PR:** d17b0e0a6fe8dc386121bf2bca0d0939578cd501 / claude/project-thread-xj1lbo
- **Area / components under test:** gateway (scan test)
- **Machine:** cloud container

## What was tested and why

Static check and known-vulnerability scan of the Go gateway module (and cmd/p2p-accounts) with the pinned Go 1.27.4 toolchain after A2b. No new third-party modules were added.

## How it was run

go vet ./... then govulncheck ./... (v1.9.0, built with GOTOOLCHAIN=go1.27.4) in P2P-AI-Gateways/Go.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 4.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `d17b0e0a6fe8` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_125936Z_gateway_d17b0e0`
