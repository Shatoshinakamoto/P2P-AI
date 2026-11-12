# 2026-11-12_103130Z_volunteer-stack_7e4449a — V1 volunteer stack mock e2e on Windows (round rd11)

- **Date (UTC) / duration:** 2026-11-12T10:31:30Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** 7e4449a / not recorded
- **Area / components under test:** volunteer-stack (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

First PC run of deploy/volunteer: scripts/volunteer_stack_e2e.sh --replace with the mock Ollama.

## How it was run

Git Bash by full path, python3 shim to Python 3.12, Docker Desktop 29.9.2, compose 5.6.1.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs` on 2026-11-12T10:58:49Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

RESULT: fail (13 failed). setup.sh exited 1 at once: mkdir: cannot change permissions of 'gateway': Permission denied (line 'mkdir -m 755 gateway'). No stack started, so every later check failed on missing files. Teardown PASS (nothing left). Host canary SKIP as expected.

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

Product fault on Windows: setup.sh uses mkdir -m, which Git Bash on NTFS cannot apply. The secrets mode check (700) would also not hold on NTFS. The stack itself was not exercised.

## Verdict: fail

setup failed before the stack started; the Windows mkdir -m fault is a real finding

## How to reproduce

Check out commit `7e4449a` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/v1/rd11-env.log`: log of the run
- `logs/v1/rd11-v1.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_103130Z_volunteer-stack_7e4449a`
