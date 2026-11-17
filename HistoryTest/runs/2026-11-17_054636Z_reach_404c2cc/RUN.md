# 2026-11-17_054636Z_reach_404c2cc — Phase 2 (p2preach 0.3.0): punch protocol, QUIC path, relay fallback, refusals, race detector; module tests; govulncheck;

- **Date (UTC) / duration:** 2026-11-17T05:46:36Z / 49.5 s
- **Requested by / task or thread:** Design STUN auto-connect without port forwarding
- **Commit / branch / PR:** 404c2cc673dd0e8fdf09c99299d43e8701a0a5a7 / not recorded
- **Area / components under test:** reach (unit test)
- **Machine:** cloud container

## What was tested and why

Same as 2026-11-17_054528Z_reach_404c2cc, with the Python test files run directly (that run's Python step could not import them).

## How it was run

Cloud container, Go 1.27.4, script p2.sh (artifact).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 13, failed 0, skipped 0 (tests); exit code 0; duration 49.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `404c2cc673dd` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/p2.sh`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_054636Z_reach_404c2cc`
