# 2026-11-23_050838Z_tandemforge-check-sandbox-win_71c73b3 — Windows check sandbox tests, round 2

- **Date (UTC) / duration:** 2026-11-23T05:08:38Z / 192.0 s
- **Requested by / task or thread:** finish-tf-ide-thread
- **Commit / branch / PR:** 71c73b3 / TandemForge#172
- **Area / components under test:** tandemforge-check-sandbox-win (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

Windows check sandbox after the optional tool-folder fix, msys64 kept on PATH.

## How it was run

same as round 1

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:/p2p-ai-ci/tf-ws-out*` on 2026-11-23T06:54:36Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

67 passed, 0 failed, 6 skipped (5 Linux/macOS-only; npm skipped: app containers cannot read npm under Program Files). Escape test: SSH key, home folder, writes outside, loopback TCP and internet all refused; child process runs.

passed 67, failed 0, skipped 6; duration 192.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

all Windows tests pass

## How to reproduce

Clone TandemForge with core.autocrlf=false at the commit, py -3.14 -m venv, pip install -r requirements.txt and -e .[dev,ollama] in packages/python, run the command as an ordinary (non-admin) user.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/commands.txt`: other evidence
- `artifacts/leftover-check.txt`: other evidence
- `artifacts/times.txt`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/sandbox.log`: log of the run
- `logs/sandbox.stderr.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/sandbox-junit.xml`: result file
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_050838Z_tandemforge-check-sandbox-win_71c73b3`
