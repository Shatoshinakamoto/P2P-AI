# 2026-11-12_115500Z_volunteer-stack_f4f4db1 — V1 volunteer stack mock e2e on Windows, Docker Desktop (round rd15)

- **Date (UTC) / duration:** 2026-11-12T11:55:00Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** f4f4db18 / 385
- **Area / components under test:** volunteer-stack (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

scripts/volunteer_stack_e2e.sh --replace with the mock Ollama, at the head of PR #385 (tls.key mode fix).

## How it was run

Git Bash by full path, python3 shim, Docker Desktop 29.9.2, compose 5.6.1.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs` on 2026-11-12T12:21:37Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

RESULT: pass. setup.sh exit 0; all three isolation probes isolated; every internal network's bridge has no host address; UID 10001 reads the server key and cannot read the CA key; 7/7 API checks (chat 15 ms, code job as sandbox user, no network); teardown: nothing left. SKIP: secrets/ mode 700 (NTFS) and the host canary (Docker Desktop), both as designed.

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

none

## Verdict: pass

all checks passed; the gateway starts on Windows

## How to reproduce

Check out commit `f4f4db18` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/v1/rd15-env.log`: log of the run
- `logs/v1/rd15-sha.txt`: log of the run
- `logs/v1/rd15-v1.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_115500Z_volunteer-stack_f4f4db1`
