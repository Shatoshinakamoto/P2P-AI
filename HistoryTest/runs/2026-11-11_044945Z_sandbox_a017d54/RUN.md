# 2026-11-11_044945Z_sandbox_a017d54 — Toolkit e2e on three sandbox OS images (debian12, ubi9, ubuntu2604)

- **Date (UTC) / duration:** 2026-11-11T04:49:45Z / 308.0 s
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** a017d5489ce029105e63d05d0d4427d97087a086 / not recorded
- **Area / components under test:** sandbox (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

Real-stack toolkits e2e (Go node, sandbox, workspace tools) once per sandbox image SANDBOX_TOOLKIT=dev-core-debian12, dev-core-ubi9, dev-core-ubuntu2604, to check that every toolkit works on each OS.

## How it was run

Windows PC, Docker Desktop. Bundle os-full.bundle (branch osmain). For each image: compose up with deploy/compose.yml, host Ollama, --profile sandbox, then docker compose --profile toolkits run --rm toolkits-e2e; stack logs collected; down --volumes.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs` on 2026-11-11T09:17:36Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

debian12 32/32, ubuntu2604 32/32, ubi9 32/33.

passed 96, failed 1, skipped not counted; duration 308.0 s.

## Failures and analysis

ubi9: 'context_tasks lists TODO, FIXME and HACK' failed. Test-setup fault in the smoke's expectation on ubi9, fixed in PR #267; product behaviour was correct.

## Verdict: partial

One check failed on one image; it was a smoke bug, not a product fault.

## How to reproduce

Check out commit `a017d5489ce0` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/o2/o2-clone.log`: log of the run
- `logs/o2/o2-debian12-e2e.log`: log of the run
- `logs/o2/o2-debian12-stack.log`: log of the run
- `logs/o2/o2-debian12-up.log`: log of the run
- `logs/o2/o2-done.txt`: log of the run
- `logs/o2/o2-env.log`: log of the run
- `logs/o2/o2-hash.txt`: log of the run
- `logs/o2/o2-pull.log`: log of the run
- `logs/o2/o2-sha.txt`: log of the run
- `logs/o2/o2-ubi9-e2e.log`: log of the run
- `logs/o2/o2-ubi9-stack.log`: log of the run
- `logs/o2/o2-ubi9-up.log`: log of the run
- `logs/o2/o2-ubuntu2604-e2e.log`: log of the run
- `logs/o2/o2-ubuntu2604-stack.log`: log of the run
- `logs/o2/o2-ubuntu2604-up.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 3 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_044945Z_sandbox_a017d54`
