# 2026-11-12_111300Z_volunteer-stack_91d5aec — V1 volunteer stack mock e2e on Windows after the mkdir fix (round rd13)

- **Date (UTC) / duration:** 2026-11-12T11:13:00Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** 91d5aec / not recorded
- **Area / components under test:** volunteer-stack (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

scripts/volunteer_stack_e2e.sh --replace with the mock Ollama on Docker Desktop, after #380.

## How it was run

Git Bash by full path, python3 shim, Docker Desktop 29.9.2, compose 5.6.1.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs` on 2026-11-12T11:32:53Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

setup.sh now passes the folder step, writes all secret/TLS files and builds the images, then exits 4: the stack did not become healthy. The gateway, sandbox and node containers were restarting (exit 2); the guard, egress and mock Ollama were healthy. The probes did not report, the five API checks got ConnectionRefused (0/5). The secrets mode check was SKIP as designed, host canary SKIP, teardown PASS. RESULT: fail (6 failed).

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

Product fault on Windows or Docker Desktop (likely file modes of bind-mounted secrets/keys on NTFS), not yet diagnosed: container logs were not captured before teardown. A diagnostic run (rd14, --keep) captures them.

## Verdict: fail

stack unhealthy; cause not in the logs

## How to reproduce

Check out commit `91d5aec` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/v1/rd13-env.log`: log of the run
- `logs/v1/rd13-v1.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_111300Z_volunteer-stack_91d5aec`
