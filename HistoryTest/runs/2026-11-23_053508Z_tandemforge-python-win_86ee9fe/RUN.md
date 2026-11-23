# 2026-11-23_053508Z_tandemforge-python-win_86ee9fe — TandemForge Python suite on Windows, round 3

- **Date (UTC) / duration:** 2026-11-23T05:35:08Z / 411.0 s
- **Requested by / task or thread:** finish-tf-ide-thread
- **Commit / branch / PR:** 86ee9fe / TandemForge#172
- **Area / components under test:** tandemforge-python-win (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

Whole suite on Windows after the SID-change fix.

## How it was run

pytest -q -rs

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:/p2p-ai-ci/tf-ws-out*` on 2026-11-23T06:54:37Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

954 passed, 1 failed, 90 skipped.

passed 954, failed 1, skipped 90; duration 411.0 s.

## Failures and analysis

Test fault: test_check_trial waited a fixed 200 polls (about 10 s); four sandboxed checks took about 12 s. Now a 60 s time limit (005c455), re-run in round 4.

## Verdict: fail

1 failure (test timing)

## How to reproduce

Clone TandemForge with core.autocrlf=false at the commit, py -3.14 -m venv, pip install -r requirements.txt and -e .[dev,ollama] in packages/python, run the command as an ordinary (non-admin) user.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/full.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/full-junit.xml`: result file
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_053508Z_tandemforge-python-win_86ee9fe`
