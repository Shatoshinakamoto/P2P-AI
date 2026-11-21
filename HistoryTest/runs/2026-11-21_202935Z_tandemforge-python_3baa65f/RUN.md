# 2026-11-21_202935Z_tandemforge-python_3baa65f — TandemForge Python suite with R1b dry run

- **Date (UTC) / duration:** 2026-11-21T20:29:35Z / 123.5 s
- **Requested by / task or thread:** Finish the TandemForge and IDE roadmaps
- **Commit / branch / PR:** 3baa65f / TandemForge claude/project-thread-8u4b8a
- **Area / components under test:** tandemforge-python (unit test)
- **Machine:** cloud container

## What was tested and why

Whole backend suite after the dry run and the choose_auto refactor of pick_model (4 new tests: auto-pick rules, explain_choice sources, dry run order/actions/blocking, dry-run API).

## How it was run

pytest in packages/python (Python 3.13 venv).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 123.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `3baa65f` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_202935Z_tandemforge-python_3baa65f`
