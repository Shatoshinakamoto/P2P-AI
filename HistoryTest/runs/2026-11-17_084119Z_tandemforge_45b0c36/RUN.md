# 2026-11-17_084119Z_tandemforge_45b0c36 — TandemForge Python backend suite after the strict CSP change

- **Date (UTC) / duration:** 2026-11-17T08:41:19Z / 114.4 s
- **Requested by / task or thread:** Sweep open security to-dos
- **Commit / branch / PR:** 45b0c36 / TandemForge claude/project-thread-1x3ij1
- **Area / components under test:** tandemforge (unit test)
- **Machine:** cloud container

## What was tested and why

Full backend pytest suite, including the CSP header test that now refuses unsafe-inline and unsafe-eval.

## How it was run

env PYTHONPATH=src:. python -m pytest -q tests in a venv with packages/python/requirements.txt, pytest and httpx. Replaces the invalid run 2026-11-17_084058Z_tandemforge_45b0c36.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 1; duration 114.4 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 1.

## How to reproduce

Check out commit `45b0c36` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_084119Z_tandemforge_45b0c36`
