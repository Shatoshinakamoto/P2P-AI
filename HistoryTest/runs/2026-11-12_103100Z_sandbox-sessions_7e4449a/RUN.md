# 2026-11-12_103100Z_sandbox-sessions_7e4449a — Sandbox session e2e under Git Bash on Windows (round rd11, after #373)

- **Date (UTC) / duration:** 2026-11-12T10:31:00Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** 7e4449a / not recorded
- **Area / components under test:** sandbox-sessions (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

scripts/sandbox-session-e2e.sh under Git Bash by full path: process sessions in a real hardened runner container.

## How it was run

Git Bash, Docker Desktop (Linux containers) 29.9.2, Go 1.27.3; builds sandbox:dev and the e2e client, throw-away key.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs` on 2026-11-12T10:58:49Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

RESULT: pass; 6 checks passed, TestSessionE2E 13.7s. Fixes the rd9 failure (openssl key path).

passed 6, failed 0, skipped not counted.

## Failures and analysis

none

## Verdict: pass

all checks passed

## How to reproduce

Check out commit `7e4449a` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/k/rd11-env.log`: log of the run
- `logs/k/rd11-k.log`: log of the run
- `logs/k/rd11-sha.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_103100Z_sandbox-sessions_7e4449a`
