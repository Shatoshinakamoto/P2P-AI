# 2026-11-17_061113Z_tandemforge_a8ff0d3 — TandemForge suite with saved gateway usage counters (after the in-memory fix)

- **Date (UTC) / duration:** 2026-11-17T06:11:13Z / 82.1 s
- **Requested by / task or thread:** client-discovery-C3-usage
- **Commit / branch / PR:** a8ff0d3 / TandemForge:claude/project-thread-c44h2m
- **Area / components under test:** tandemforge (unit test)
- **Machine:** cloud container

## What was tested and why

Whole TandemForge Python suite at a8ff0d3, re-run after 2026-11-17_060858Z failed in test_p2pai_provider.py.

## How it was run

pytest -q tests/ in packages/python, Python 3.13 scratch venv.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 82.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `a8ff0d3` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_061113Z_tandemforge_a8ff0d3`
