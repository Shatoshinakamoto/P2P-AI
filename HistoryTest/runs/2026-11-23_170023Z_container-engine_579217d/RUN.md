# 2026-11-23_170023Z_container-engine_579217d — volunteer_stack_e2e.sh on the PC's Docker Desktop with the Windows-podman mode test change

- **Date (UTC) / duration:** 2026-11-23T17:00:23Z / not recorded
- **Requested by / task or thread:** Use Docker or Podman instead of WSL thread
- **Commit / branch / PR:** 579217d9 / claude/project-thread-0fo2r5
- **Area / components under test:** container-engine (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

Regression check for the same change on Docker: on Docker Desktop the tls/ mode test must still run in full (UID 10001 reads the server key and cannot read the CA key).

## How it was run

P2P_CONTAINER_ENGINE=docker bash scripts/volunteer_stack_e2e.sh --replace --no-canary in its own clone under D:\p2p-ai-ci (Git Bash, Docker Desktop 29.9.2). Only key lines were archived (the full 577-line log stays on the PC).

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

RESULT: pass, rc 0. 28 PASS, 0 FAIL, 2 SKIP (secrets/ mode on NTFS, host canary by option). The full mode test passed; chat 8 ms; code jobs as the sandbox user with no network; probes 20/20 isolated each.

passed 28, failed 0, skipped 2.

## Failures and analysis

none

## Verdict: pass

every check passed, including the full mode test

## How to reproduce

P2P_CONTAINER_ENGINE=docker bash scripts/volunteer_stack_e2e.sh --replace --no-canary

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/docker-e2e-key-lines.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_170023Z_container-engine_579217d`
