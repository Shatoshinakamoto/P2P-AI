# 2026-11-30_071307Z_gateway-windows-backends_58938d1 — Flow package and gateway tests for Windows sandbox backends

- **Date (UTC) / duration:** 2026-11-30T07:13:07Z / 135.0 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 58938d16 / claude/project-thread-d5ie8a
- **Area / components under test:** gateway-windows-backends (unit test)
- **Machine:** cloud container

## What was tested and why

internal/flow and internal/gateway after adding sandbox backend fields, Windows copy backend routing, GATEWAY_FLOW_WINDOWS_BACKENDS, owner windows_backends and flow key windows.backends.

## How it was run

go test -count=1 ./internal/flow/ ./internal/gateway/ in P2P-AI-Gateways/Go on the cloud container

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 2, failed 0, skipped 0 (packages); exit code 0; duration 135.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `58938d16` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-30_071307Z_gateway-windows-backends_58938d1`
