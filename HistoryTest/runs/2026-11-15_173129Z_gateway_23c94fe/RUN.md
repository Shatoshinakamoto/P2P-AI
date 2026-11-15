# 2026-11-15_173129Z_gateway_23c94fe — PR 495 retest: Go gateway suite on main d2491a32

- **Date (UTC) / duration:** 2026-11-15T17:31:29Z / 123.7 s
- **Requested by / task or thread:** Merge PR 495 (instant pickup) after a retest on latest main (enterprise-release thread)
- **Commit / branch / PR:** 23c94fe67b0a4353b512ba41564cbf0c3266883c / PR 495
- **Area / components under test:** gateway (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

All Go gateway packages on PR 495's head after its rebase onto main d2491a32 (main changed the gateway's agent runs and config since the branch was tested).

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 4, failed 0, skipped 1 (packages); exit code 0; duration 123.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `23c94fe67b0a` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_173129Z_gateway_23c94fe`
