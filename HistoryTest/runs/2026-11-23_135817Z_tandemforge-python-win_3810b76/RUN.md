# 2026-11-23_135817Z_tandemforge-python-win_3810b76 — TandemForge PR #174 at 3810b76 on the PC: whole Python suite

- **Date (UTC) / duration:** 2026-11-23T13:58:17Z / 458.0 s
- **Requested by / task or thread:** ide-tf-finish-thread
- **Commit / branch / PR:** 3810b76 / TandemForge #174
- **Area / components under test:** tandemforge-python-win (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

Rerun after fixing the duplicate pytest check that failed 2 tests in round 4.

## How it was run

tf-ws detached at 3810b76, venv Python 3.14.10: pytest test_check_detect.py + test_mission_scope.py -q -rs, then python -m pytest -q -p no:randomly.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Targeted 15 passed. Whole suite 960 passed, 0 failed, 91 skipped (431 s); 11 FastAPI on_event deprecation warnings as before.

passed 960, failed not counted, skipped 91; duration 458.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Check out commit `3810b76` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/README.md`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/tf/01-checkout.log`: log of the run
- `logs/tf/02-pytest-targeted.log`: log of the run
- `logs/tf/03-pytest-full.log`: log of the run
- `logs/tf/steps.md`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_135817Z_tandemforge-python-win_3810b76`
