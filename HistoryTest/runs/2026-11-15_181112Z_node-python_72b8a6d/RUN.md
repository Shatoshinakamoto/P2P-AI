# 2026-11-15_181112Z_node-python_72b8a6d — Python node suite with the backend breaker

- **Date (UTC) / duration:** 2026-11-15T18:11:12Z / 171.4 s
- **Requested by / task or thread:** Backend-crash stall fix (enterprise-release thread)
- **Commit / branch / PR:** 72b8a6d65924438e21e3157ea6721bb8e05130a1 / local/node-job-limits
- **Area / components under test:** node-python (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

Full Python node suite after the backend circuit breaker (tests/test_backend_breaker.py added).

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 171.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `72b8a6d65924` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_181112Z_node-python_72b8a6d`
