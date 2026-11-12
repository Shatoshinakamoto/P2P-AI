# 2026-11-12_081820Z_sandbox-sessions_28ea851 — sandbox-session-e2e.sh under Git Bash on Windows (K)

- **Date (UTC) / duration:** 2026-11-12T08:18:20Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** 28ea85157b3dca7be5e69382a9260a705c06dfe0 / not recorded
- **Area / components under test:** sandbox-sessions (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

Process sessions in a real runner container via scripts/sandbox-session-e2e.sh (PR #357).

## How it was run

Windows PC, C:\Program Files\Git\bin\bash.exe with Git usr\bin on PATH, image p2p-ai/sandbox:dev.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs` on 2026-11-12T09:51:46Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

The script stopped at key generation: 'Could not open file or uri for loading private key ... /tmp/tmp.X/key.pem'. No PASS lines.

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

openssl could not read the key from the /tmp path that Git Bash's mktemp made: a path-translation problem between Git Bash and the openssl that ran (or a Windows openssl earlier on PATH). Reported to the toolkit thread.

## Verdict: fail

The script did not reach the runner; rd9 harness or script portability problem to fix and re-run.

## How to reproduce

Check out commit `28ea85157b3d` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/ses/rd9-sessions-e2e.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_081820Z_sandbox-sessions_28ea851`
