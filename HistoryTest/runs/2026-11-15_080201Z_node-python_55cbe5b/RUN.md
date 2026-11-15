# 2026-11-15_080201Z_node-python_55cbe5b — Python node suite with instant pickup

- **Date (UTC) / duration:** 2026-11-15T08:02:01Z / 162.0 s
- **Requested by / task or thread:** Node routing: instant pickup and measured start latency (enterprise-release thread)
- **Commit / branch / PR:** 55cbe5b2189dfa6744a8aa47b2e53cc0618dc517 / local/instant-pickup
- **Area / components under test:** node-python (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

Full Python node suite after instant pickup (tests/test_instant_pickup.py added). Rerun of the invalid 2026-11-15_074741Z_node-python_55cbe5b with the system Python.

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 162.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `55cbe5b2189d` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_080201Z_node-python_55cbe5b`
