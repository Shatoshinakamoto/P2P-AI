# 2026-11-23_051208Z_tandemforge-python-win_71c73b3 — TandemForge Python suite on Windows, round 2

- **Date (UTC) / duration:** 2026-11-23T05:12:08Z / 433.0 s
- **Requested by / task or thread:** finish-tf-ide-thread
- **Commit / branch / PR:** 71c73b3 / TandemForge#172
- **Area / components under test:** tandemforge-python-win (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

Whole suite on Windows after the round-1 fixes.

## How it was run

pytest -q -rs

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:/p2p-ai-ci/tf-ws-out*` on 2026-11-23T06:54:37Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

936 passed, 18 failed, 90 skipped.

passed 936, failed 18, skipped 90; duration 433.0 s.

## Failures and analysis

Product fault: load() with another database changes the AppContainer SID but the tool-folder cache kept saying 'already shared', so checks exited 106 ('failed to locate pyvenv.cfg: Access is denied'). Diagnostics (isolated, pair, prefix runs) in artifacts. Fixed in 86ee9fe.

## Verdict: fail

18 failures, one cause

## How to reproduce

Clone TandemForge with core.autocrlf=false at the commit, py -3.14 -m venv, pip install -r requirements.txt and -e .[dev,ollama] in packages/python, run the command as an ordinary (non-admin) user.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/diag-checklog.jsonl`: other evidence
- `artifacts/diag-isolated.log`: other evidence
- `artifacts/diag-pair.log`: other evidence
- `artifacts/diag-prefix-junit.xml`: other evidence
- `artifacts/diag-prefix.log`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/full.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/full-junit.xml`: result file
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 2 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_051208Z_tandemforge-python-win_71c73b3`
