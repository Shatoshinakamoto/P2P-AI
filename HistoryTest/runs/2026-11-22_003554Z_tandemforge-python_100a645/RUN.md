# 2026-11-22_003554Z_tandemforge-python_100a645 — TandemForge Python tests after the Windows fix for the mission check sandbox tests

- **Date (UTC) / duration:** 2026-11-22T00:35:54Z / 127.7 s
- **Requested by / task or thread:** Finish the TandemForge and IDE roadmaps
- **Commit / branch / PR:** 100a645 / TandemForge claude/project-thread-8u4b8a
- **Area / components under test:** tandemforge-python (unit test)
- **Machine:** cloud container

## What was tested and why

Whole backend test suite after making tool_folders compare POSIX system folders in the same path form and setting USERPROFILE in the test home fixture (the PC CI run of 3da341d failed 2 of 918 in tests/test_check_sandbox.py on Windows). Linux cloud run; the Windows confirmation is the next PC CI run of this commit.

## How it was run

Fresh venv with requirements.txt and the package installed editable; python -m pytest -q.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 127.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `100a645` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-22_003554Z_tandemforge-python_100a645`
