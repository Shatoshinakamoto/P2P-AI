# 2026-11-14_193553Z_selftrain_97df769 — Self-training batch st5c on the Windows PC: docker-selftrain compose test

- **Date (UTC) / duration:** 2026-11-14T19:35:53Z / 89.0 s
- **Requested by / task or thread:** Design idle-time network self-training
- **Commit / branch / PR:** 97df769f5bebf15e5854ae1320d5ce018823de48 / claude/project-thread-wray30
- **Area / components under test:** selftrain (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

The Docker step of batch st5b again, after the fix that lets docker-selftrain take --report/--logs: the two-node compose stack (Python node image, mock Ollama, no host port) with GATEWAY_SELF_TRAINING=true and both node containers opted in through P2P_NODE_SELF_TRAINING=1, checked by deploy/smoke_selftrain.py.

## How it was run

D:\p2p-ai-ci\run-st5c.cmd on a fresh clone of bundle st5c-97df769f.bundle: python scripts\p2p.py docker-selftrain --report ..\logs\st5c-docker-report.json --logs ..\logs\st5c-docker-logs. Docker Desktop 29.9.2 (WSL2), Compose 5.6.1. No other compose project was running (compose-ls-before).

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

smoke_selftrain.py 9 passed, 0 failed: score view on and 401 without a key; a score row within the wait (8 graded tasks, four categories, trust trusted, counts only); the mocks served exactly 8 generations per stored run; sent equals completed, none in flight; pause and resume. Whole run 88.8 s (the smoke 61 s, image build from cache 3.6 s); cleanup ok, report result pass.

passed 9, failed 0, skipped not counted; duration 89.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

On a host with Docker: python scripts/p2p.py docker-selftrain --report r.json --logs logs (docs/commands/p2p-docker-selftrain.md).

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/p2p-ai-selftrain-8d683a8b2ecb.log`: log of the run
- `logs/st5c-clone.log`: log of the run
- `logs/st5c-compose-ls-after.txt`: log of the run
- `logs/st5c-compose-ls-before.txt`: log of the run
- `logs/st5c-docker-report.json`: log of the run
- `logs/st5c-docker-selftrain.log`: log of the run
- `logs/st5c-done.txt`: log of the run
- `logs/st5c-env.log`: log of the run
- `logs/st5c-hash.txt`: log of the run
- `logs/st5c-sha.txt`: log of the run
- `logs/st5c-start.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 2 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-14_193553Z_selftrain_97df769`
