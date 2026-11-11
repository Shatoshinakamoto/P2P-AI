# 2026-11-11_143931Z_gateway-python_0a085a2 — Python gateway unit and mock-node tests: requirements fail closed

- **Date (UTC) / duration:** 2026-11-11T14:39:31Z / 1.4 s
- **Requested by / task or thread:** Build platform roadmap phases 2 to 7
- **Commit / branch / PR:** 0a085a203b90fff7661f548abb118d21f311508f / local/pycaps
- **Area / components under test:** gateway-python (unit test)
- **Machine:** cloud container

## What was tested and why

Full test suite after the requirements refusal.

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 83, failed 0, skipped 1 (tests); exit code 0; duration 1.4 s.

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

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_143931Z_gateway-python_0a085a2`
