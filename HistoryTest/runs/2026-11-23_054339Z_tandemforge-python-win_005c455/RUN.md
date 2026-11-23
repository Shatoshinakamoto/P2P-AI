# 2026-11-23_054339Z_tandemforge-python-win_005c455 — Check trial tests on Windows, round 4

- **Date (UTC) / duration:** 2026-11-23T05:43:39Z / 13.0 s
- **Requested by / task or thread:** finish-tf-ide-thread
- **Commit / branch / PR:** 005c455 / TandemForge#172
- **Area / components under test:** tandemforge-python-win (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

Re-run of the one file that failed in round 3, after its wait became a time limit.

## How it was run

pytest tests/test_check_trial.py -v

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:/p2p-ai-ci/tf-ws-out*` on 2026-11-23T06:54:37Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

2 passed, 0 failed. Run on its own, not in full-suite order.

passed 2, failed 0, skipped 0; duration 13.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

the failing test passes

## How to reproduce

Clone TandemForge with core.autocrlf=false at the commit, py -3.14 -m venv, pip install -r requirements.txt and -e .[dev,ollama] in packages/python, run the command as an ordinary (non-admin) user.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/commands.txt`: other evidence
- `artifacts/times.txt`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/trial.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- `results/trial-junit.xml`: result file

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_054339Z_tandemforge-python-win_005c455`
