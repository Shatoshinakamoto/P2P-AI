# 2026-11-23_042904Z_tandemforge-check-sandbox-win_ee29473 — Windows check sandbox tests, round 1

- **Date (UTC) / duration:** 2026-11-23T04:29:04Z / 158.0 s
- **Requested by / task or thread:** finish-tf-ide-thread
- **Commit / branch / PR:** ee29473 / TandemForge#172
- **Area / components under test:** tandemforge-check-sandbox-win (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

New Windows mission-check sandbox (AppContainer + job object, children allowed) and its unit tests, on the real PC.

## How it was run

pytest tests/test_check_sandbox.py tests/test_hostrun_windows.py -v -rs

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:/p2p-ai-ci/tf-ws-out*` on 2026-11-23T06:54:33Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

63 passed, 4 failed, 4 skipped. Self-test passed with every probe check true.

passed 63, failed 4, skipped 4; duration 158.0 s.

## Failures and analysis

Product fault: a PATH folder owned by Administrators (C:/msys64/mingw64/bin) cannot be granted (icacls error 5), and Grants.apply aborted the whole share, so no sandboxed check ran. Test fault: the Linux spec test unpacked an error string on Windows. Fixed in 71c73b3.

## Verdict: fail

4 failures

## How to reproduce

Clone TandemForge with core.autocrlf=false at the commit, py -3.14 -m venv, pip install -r requirements.txt and -e .[dev,ollama] in packages/python, run the command as an ordinary (non-admin) user.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/commands.txt`: other evidence
- `artifacts/hardware.txt`: other evidence
- `artifacts/pip-freeze.txt`: other evidence
- `artifacts/times.txt`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/sandbox.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/sandbox-junit.xml`: result file
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 2 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_042904Z_tandemforge-check-sandbox-win_ee29473`
