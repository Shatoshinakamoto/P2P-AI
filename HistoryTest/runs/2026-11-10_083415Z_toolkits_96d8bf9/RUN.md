# 2026-11-10_083415Z_toolkits_96d8bf9 — Toolkits e2e with qwen2.5:14b, agent run and approval, govulncheck

- **Date (UTC) / duration:** 2026-11-10T08:34:15Z / 174.0 s
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** 96d8bf90b0d8e174a9e05641b142cc4797a3d9ac / not recorded
- **Area / components under test:** toolkits (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

Real-model toolkit e2e incl. an agent run that adds a task and waits for approval, image proof step, Windows Go gateway tests and govulncheck after the approvals parsing fix (#222).

## How it was run

Windows PC, single compose project, host Ollama qwen2.5:14b, P2P_NODE_RAM_GB=64, GOTOOLCHAIN go1.27.3 for govulncheck.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs` on 2026-11-11T09:21:06Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

23/23 checks passed; Windows Go gateway tests ok; govulncheck: no vulnerabilities found.

passed 23, failed 0, skipped not counted; duration 174.0 s.

## Failures and analysis

None.

## Verdict: pass

All checks passed.

## How to reproduce

Check out commit `96d8bf90b0d8` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/tk/tk-clone.log`: log of the run
- `logs/tk/tk-done.txt`: log of the run
- `logs/tk/tk-e2e.log`: log of the run
- `logs/tk/tk-env.log`: log of the run
- `logs/tk/tk-govuln-gw.log`: log of the run
- `logs/tk/tk-gw-go.log`: log of the run
- `logs/tk/tk-hash.txt`: log of the run
- `logs/tk/tk-images.txt`: log of the run
- `logs/tk/tk-proof.log`: log of the run
- `logs/tk/tk-pull.log`: log of the run
- `logs/tk/tk-sha.txt`: log of the run
- `logs/tk/tk-stack.log`: log of the run
- `logs/tk/tk-up.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-10_083415Z_toolkits_96d8bf9`
