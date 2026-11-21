# 2026-11-21_180428Z_tandemforge-python_d75d0df — TandemForge Python suite with project notes (R3) and R5

- **Date (UTC) / duration:** 2026-11-21T18:04:28Z / 120.0 s
- **Requested by / task or thread:** Finish the TandemForge and IDE roadmaps
- **Commit / branch / PR:** d75d0df / TandemForge claude/project-thread-8u4b8a
- **Area / components under test:** tandemforge-python (unit test)
- **Machine:** cloud container

## What was tested and why

Full backend test suite at the commit that holds R3 (project notes, 11 new tests) and R5 (no Python source change besides scripts/bench.py).

## How it was run

python -m pytest -q in packages/python (venv with requirements.txt)

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 120.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `d75d0df` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_180428Z_tandemforge-python_d75d0df`
