# 2026-11-23_043254Z_tandemforge-python-win_ee29473 — TandemForge Python suite on Windows, round 1

- **Date (UTC) / duration:** 2026-11-23T04:32:54Z / 649.0 s
- **Requested by / task or thread:** finish-tf-ide-thread
- **Commit / branch / PR:** ee29473 / TandemForge#172
- **Area / components under test:** tandemforge-python-win (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

Whole Python suite on Windows after the check sandbox change.

## How it was run

pytest -q -rs

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:/p2p-ai-ci/tf-ws-out*` on 2026-11-23T06:54:36Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

931 passed, 23 failed, 88 skipped. Diagnostic re-run without msys64 on PATH (artifacts): 46 passed, 4 failed.

passed 931, failed 23, skipped 88; duration 649.0 s.

## Failures and analysis

All 23 from the share failure above (checks never ran). Diagnostic run showed the Linux test left the Windows lock held and that per-check re-granting of PATH folders was slow.

## Verdict: fail

23 failures, one cause

## How to reproduce

Clone TandemForge with core.autocrlf=false at the commit, py -3.14 -m venv, pip install -r requirements.txt and -e .[dev,ollama] in packages/python, run the command as an ordinary (non-admin) user.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/diag-no-msys-junit.xml`: other evidence
- `artifacts/diag-no-msys.log`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/full.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/full-junit.xml`: result file
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 2 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_043254Z_tandemforge-python-win_ee29473`
