# 2026-11-11_143932Z_gateway-ts_0a085a2 — TypeScript gateway tests: requirements fail closed

- **Date (UTC) / duration:** 2026-11-11T14:39:32Z / 2.6 s
- **Requested by / task or thread:** Build platform roadmap phases 2 to 7
- **Commit / branch / PR:** 0a085a203b90fff7661f548abb118d21f311508f / local/pycaps
- **Area / components under test:** gateway-ts (unit test)
- **Machine:** cloud container

## What was tested and why

tsc build and node --test suite after the requirements refusal.

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 63, failed 0, skipped 0 (packages); exit code 0; duration 2.6 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `0a085a203b90` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_143932Z_gateway-ts_0a085a2`
