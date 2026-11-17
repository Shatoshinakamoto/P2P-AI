# 2026-11-17_132438Z_tandemforge_b279d97 — TandemForge Python suite after the no-AF_UNIX fix

- **Date (UTC) / duration:** 2026-11-17T13:24:38Z / 117.0 s
- **Requested by / task or thread:** Finish housekeeping and leftover work
- **Commit / branch / PR:** b279d97 / TandemForge claude/project-thread-0kt5oi
- **Area / components under test:** tandemforge (unit test)
- **Machine:** cloud container

## What was tested and why

Whole packages/python suite incl. the new test_hostrun_no_unix.py (host runner importable without Unix sockets, start refused)

## How it was run

pytest in a scratch venv from packages/python/requirements.txt; Linux, so the Windows path is simulated by the new test

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 117.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `b279d97` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_132438Z_tandemforge_b279d97`
