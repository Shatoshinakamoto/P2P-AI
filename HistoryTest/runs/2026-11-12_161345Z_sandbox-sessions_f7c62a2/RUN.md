# 2026-11-12_161345Z_sandbox-sessions_f7c62a2 — sandbox-session-e2e.sh with Landlock confinement on Docker Desktop (PC)

- **Date (UTC) / duration:** 2026-11-12T16:13:45Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** f7c62a2 / not recorded
- **Area / components under test:** sandbox-sessions (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

Process sessions and job confinement (TestSessionE2E, TestConfineE2E) in a real sandbox runner on Docker Desktop. Question: does the Docker Desktop WSL2 kernel have Landlock.

## How it was run

bash scripts/sandbox-session-e2e.sh from Git Bash, fresh build.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `/mnt/project-files/history-in/toolkits/rd26-f7c62a2` on 2026-11-12T16:13:45Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

RESULT: pass. Docker Desktop kernel 6.18.58.1-microsoft-standard-WSL2. TestConfineE2E: jobs confined with Landlock ABI 7; a job cannot delete the runner socket or write /tmp or the work root; the runner keeps serving; /dev/shm is emptied between jobs. TestSessionE2E 6/6.

passed 10, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

bash scripts/sandbox-session-e2e.sh in Git Bash (MSYS_NO_PATHCONV=1).

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/rd26-docker-kernel.log`: log of the run
- `logs/rd26-env.log`: log of the run
- `logs/rd26-sandbox.log`: log of the run
- `logs/rd26-sha.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_161345Z_sandbox-sessions_f7c62a2`
