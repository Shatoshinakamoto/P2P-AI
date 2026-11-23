# 2026-11-23_130000Z_tandemforge-check-sandbox-win_948951d — Diagnosis: Python 3.13+ owner-only folders in the Windows check sandbox

- **Date (UTC) / duration:** 2026-11-23T13:00:00Z / 600.0 s
- **Requested by / task or thread:** ide-tf-finish-thread
- **Commit / branch / PR:** 948951d / TandemForge #174
- **Area / components under test:** tandemforge-check-sandbox-win (manual test)
- **Machine:** user PC (Windows)

## What was tested and why

Find why pytest's cache got 'Access is denied' inside the Windows check sandbox.

## How it was run

acl-probe.py ran four cases through check_sandbox wrap/finish on scratch projects with the venv Python 3.14.10, recording icacls of every created folder; control run outside the sandbox.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

plain mkdir: writes (inherits the container grant). mkdir(0o700) and tempfile.mkdtemp: PermissionError 13 (protected SYSTEM/Administrators/OWNER RIGHTS DACL, no container SID). pytest tmp_path: error at setup in AC\Temp. Same DACL outside the sandbox, so Python sets it.

passed not counted, failed not counted, skipped not counted; duration 600.0 s.

## Failures and analysis

Confirms the bug; fix is the sitecustomize mkdir shim in TF #174 (e646b00), to be verified in the next PC round. Also found: 49 leftover TandemForge.HostRun.* AppContainer profiles (never deleted).

## Verdict: fail

No reason recorded.

## How to reproduce

Check out commit `948951d` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/sandbox/RESULT.md`: log of the run
- `logs/sandbox/acl-probe.json`: log of the run
- `logs/sandbox/acl-probe.log`: log of the run
- `logs/sandbox/acl-probe.py`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_130000Z_tandemforge-check-sandbox-win_948951d`
